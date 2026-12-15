//go:build e2e
// +build e2e

/*
 Copyright (c) 2026 Oracle and/or its affiliates.

 Licensed under the Apache License, Version 2.0 (the "License");
 you may not use this file except in compliance with the License.
 You may obtain a copy of the License at

      https://www.apache.org/licenses/LICENSE-2.0

 Unless required by applicable law or agreed to in writing, software
 distributed under the License is distributed on an "AS IS" BASIS,
 WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 See the License for the specific language governing permissions and
 limitations under the License.
*/

package e2e

import (
	"cmp"
	"context"
	"os"
	"os/exec"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	infrav3 "github.com/oracle/cluster-api-provider-oci/api/v1beta3"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	capi_e2e "sigs.k8s.io/cluster-api/test/e2e"
	"sigs.k8s.io/cluster-api/test/framework"
	"sigs.k8s.io/cluster-api/test/framework/clusterctl"
	"sigs.k8s.io/cluster-api/util"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	providerUpgradeLabel = "ProviderUpgrade"
	// The last condition-bridge revision: its controller and CRDs both use v1beta2 storage.
	bridgeRevision = "4f41789ff233d02988e35c151da2b40fc54f34a3"
	// Synthetic versions in the test's private clusterctl repository.
	bridgeVersion    = "v1.0.0"
	candidateVersion = "v1.0.1"
)

var _ = Describe("CAPOCI provider upgrade", Label(providerUpgradeLabel), func() {
	It("preserves an existing workload and scales it after migration to v1beta3 storage [DailyTests] [ProviderUpgrade]", func(ctx SpecContext) {
		const spec = "provider-upgrade"
		name := "oci-upgrade-" + util.RandomString(6)
		config, repo := providerUpgradeRepository(ctx, name)
		config.ManagementClusterName = name
		scheme := initScheme()
		Expect(infrav3.AddToScheme(scheme)).To(Succeed())
		provider, mgmt := setupBootstrapCluster(config, scheme, false)
		// Keep the management cluster if workload cleanup fails so that OCI finalizers can retry.
		workloadClean := true
		DeferCleanup(func() {
			if !skipCleanup && workloadClean {
				tearDown(provider, mgmt)
			}
		})

		controllers := config.GetIntervals(spec, "wait-controllers")
		workers := config.GetIntervals(spec, "wait-worker-nodes")
		version := config.MustGetVariable(capi_e2e.KubernetesVersion)
		artifacts := filepath.Join(artifactFolder, name)
		logs := filepath.Join(artifacts, "clusters", name)
		By("Installing the bridge CAPOCI controller and v1beta2-storage CRDs")
		clusterctl.InitManagementClusterAndWatchControllerLogs(ctx, clusterctl.InitManagementClusterAndWatchControllerLogsInput{
			ClusterProxy:            mgmt,
			ClusterctlConfigPath:    repo,
			InfrastructureProviders: []string{"oci:" + bridgeVersion},
			LogFolder:               logs,
		}, controllers...)
		waitForCAPOCIStorage(ctx, mgmt.GetClient(), "v1beta2", controllers)

		ns, cancel, err := setupSpecNamespace(ctx, name, mgmt, artifacts)
		Expect(err).NotTo(HaveOccurred())
		result := &clusterctl.ApplyClusterTemplateAndWaitResult{}
		workloadClean = false
		DeferCleanup(func(cleanupCtx SpecContext) {
			dumpSpecResourcesAndCleanup(cleanupCtx, cleanupInput{
				SpecName: spec, ClusterProxy: mgmt, ClusterctlConfigPath: repo,
				ArtifactFolder: artifacts, Namespace: ns, CancelWatches: cancel,
				Cluster: result.Cluster, IntervalsGetter: config.GetIntervals, SkipCleanup: skipCleanup,
			})
			workloadClean = true
		})

		By("Provisioning one kubeadm control plane and one worker using the bridge template")
		clusterctl.ApplyClusterTemplateAndWait(ctx, clusterctl.ApplyClusterTemplateAndWaitInput{
			ClusterProxy: mgmt,
			ConfigCluster: clusterctl.ConfigClusterInput{
				ClusterctlConfigPath:     repo,
				KubeconfigPath:           mgmt.GetKubeconfigPath(),
				LogFolder:                logs,
				InfrastructureProvider:   "oci:" + bridgeVersion,
				Namespace:                ns.Name,
				ClusterName:              name,
				KubernetesVersion:        version,
				ControlPlaneMachineCount: ptr.To[int64](1),
				WorkerMachineCount:       ptr.To[int64](1),
			},
			WaitForClusterIntervals:      config.GetIntervals(spec, "wait-cluster"),
			WaitForControlPlaneIntervals: config.GetIntervals(spec, "wait-control-plane"),
			WaitForMachineDeployments:    workers,
		}, result)
		Expect(result.MachineDeployments).To(HaveLen(1))
		workload := mgmt.GetWorkloadCluster(ctx, ns.Name, name)
		waitForNodes := func(count int) {
			framework.WaitForNodesReady(ctx, framework.WaitForNodesReadyInput{
				Lister: workload.GetClient(), KubernetesVersion: version, Count: count, WaitForNodesReady: workers,
			})
		}
		waitForNodes(2)
		before := machineIdentities(ctx, mgmt.GetClient(), result.Cluster, "v1beta2")
		Expect(before).To(HaveLen(2))

		By("Upgrading only CAPOCI and waiting for the CRD migrator")
		clusterctl.UpgradeManagementClusterAndWait(ctx, clusterctl.UpgradeManagementClusterAndWaitInput{
			ClusterProxy:            mgmt,
			ClusterctlConfigPath:    repo,
			InfrastructureProviders: []string{"oci:" + candidateVersion},
			LogFolder:               logs,
		}, controllers...)
		waitForCAPOCIStorage(ctx, mgmt.GetClient(), "v1beta3", controllers)
		waitForInfraProvisioned(ctx, mgmt.GetClient(), result.Cluster, 2, workers...)
		for _, apiVersion := range []string{"v1beta1", "v1beta2", "v1beta3"} {
			Expect(machineIdentities(ctx, mgmt.GetClient(), result.Cluster, apiVersion)).To(Equal(before), "machine identity changed through %s", apiVersion)
		}

		By("Scaling the existing MachineDeployment and waiting for the new worker to be Ready")
		framework.ScaleAndWaitMachineDeployment(ctx, framework.ScaleAndWaitMachineDeploymentInput{
			ClusterProxy:              mgmt,
			Cluster:                   result.Cluster,
			MachineDeployment:         result.MachineDeployments[0],
			Replicas:                  2,
			WaitForMachineDeployments: workers,
		})
		waitForNodes(3)
		waitForInfraProvisioned(ctx, mgmt.GetClient(), result.Cluster, 3, workers...)
		after := machineIdentities(ctx, mgmt.GetClient(), result.Cluster, "v1beta3")
		Expect(after).To(HaveLen(3))
		for uid, identity := range before {
			Expect(after).To(HaveKeyWithValue(uid, identity))
		}
	})
})

// Build a separate repository only when this spec is selected. The suite's shared
// management cluster and repository may be in use by other Ginkgo processes.
func providerUpgradeRepository(ctx context.Context, name string) (*clusterctl.E2EConfig, string) {
	dir, err := filepath.Abs(filepath.Join(artifactFolder, name))
	Expect(err).NotTo(HaveOccurred())
	Expect(os.MkdirAll(dir, 0750)).To(Succeed())
	arch := cmp.Or(os.Getenv("ARCH"), "amd64")
	build := exec.CommandContext(ctx, "bash", "../../scripts/prepare-provider-upgrade.sh", dir, arch, bridgeRevision)
	build.Stdout, build.Stderr = GinkgoWriter, GinkgoWriter
	Expect(build.Run()).To(Succeed(), "staging the Stage 1 provider")
	config := e2eConfig.DeepCopy()
	config.Images = append(config.Images, clusterctl.ContainerImage{Name: "localhost/capoci-e2e-bridge-" + arch + ":" + bridgeRevision, LoadBehavior: clusterctl.MustLoadImage})
	for i := range config.Providers {
		provider := &config.Providers[i]
		if provider.Name != "oci" || provider.Type != "InfrastructureProvider" {
			continue
		}
		Expect(provider.Versions).To(HaveLen(1), "expected one CAPOCI candidate in the suite configuration")
		candidate := provider.Versions[0]
		candidate.Name = candidateVersion
		bridge := clusterctl.ProviderVersionSource{
			Name:     bridgeVersion,
			Contract: "v1beta1",
			Type:     clusterctl.URLSource,
			Value:    filepath.Join(dir, "components.yaml"),
			Files: []clusterctl.Files{
				{SourcePath: filepath.Join(dir, "metadata.yaml"), TargetName: "metadata.yaml"},
				{SourcePath: filepath.Join(dir, "cluster-template.yaml"), TargetName: "cluster-template.yaml"},
			},
		}
		provider.Versions = []clusterctl.ProviderVersionSource{candidate, bridge}
		return config, createClusterctlLocalRepository(config, filepath.Join(dir, "repository"))
	}
	Fail("CAPOCI candidate missing from E2E configuration")
	return nil, ""
}

func waitForCAPOCIStorage(ctx context.Context, reader client.Reader, version string, intervals []interface{}) {
	Eventually(func(g Gomega) {
		crds := &apiextensionsv1.CustomResourceDefinitionList{}
		g.Expect(reader.List(ctx, crds)).To(Succeed())
		var migrated []string
		for _, crd := range crds.Items {
			if crd.Spec.Group != "infrastructure.cluster.x-k8s.io" || crd.Spec.Names.Kind == "OCIClusterIdentity" {
				continue
			}
			g.Expect(crd.Status.StoredVersions).To(ConsistOf(version), crd.Name)
			migrated = append(migrated, crd.Spec.Names.Kind)
		}
		g.Expect(migrated).To(ContainElements("OCICluster", "OCIMachine", "OCIMachineTemplate"))
	}, intervals...).Should(Succeed())
}

func waitForInfraProvisioned(ctx context.Context, reader client.Reader, cluster *clusterv1.Cluster, machineCount int, intervals ...interface{}) {
	By("Reading the provisioned cluster and machines through CAPOCI v1beta3")
	Eventually(func(g Gomega) {
		infra := &infrav3.OCICluster{}
		g.Expect(reader.Get(ctx, client.ObjectKey{Namespace: cluster.Namespace, Name: cluster.Spec.InfrastructureRef.Name}, infra)).To(Succeed())
		g.Expect(infra.Status.Initialization.Provisioned).To(HaveValue(BeTrue()))
		g.Expect(meta.IsStatusConditionTrue(infra.Status.Conditions, clusterv1.ReadyCondition)).To(BeTrue(), "OCICluster %s: %+v", infra.Name, infra.Status.Conditions)

		machines := &infrav3.OCIMachineList{}
		g.Expect(reader.List(ctx, machines, client.InNamespace(cluster.Namespace), client.MatchingLabels{clusterv1.ClusterNameLabel: cluster.Name})).To(Succeed())
		g.Expect(machines.Items).To(HaveLen(machineCount))
		for _, machine := range machines.Items {
			g.Expect(machine.Status.Initialization.Provisioned).To(HaveValue(BeTrue()), "OCIMachine %s", machine.Name)
			g.Expect(meta.IsStatusConditionTrue(machine.Status.Conditions, clusterv1.ReadyCondition)).To(BeTrue(), "OCIMachine %s: %+v", machine.Name, machine.Status.Conditions)
		}
	}, intervals...).Should(Succeed())
}

type machineIdentity struct {
	infraUID   types.UID
	instanceID string
}

func machineIdentities(ctx context.Context, reader client.Reader, cluster *clusterv1.Cluster, version string) map[types.UID]machineIdentity {
	machines := &unstructured.UnstructuredList{}
	machines.SetGroupVersionKind(schema.GroupVersionKind{Group: "infrastructure.cluster.x-k8s.io", Version: version, Kind: "OCIMachineList"})
	Expect(reader.List(ctx, machines, client.InNamespace(cluster.Namespace), client.MatchingLabels{clusterv1.ClusterNameLabel: cluster.Name})).To(Succeed())
	ids := map[types.UID]machineIdentity{}
	for _, m := range machines.Items {
		id, found, err := unstructured.NestedString(m.Object, "spec", "instanceId")
		Expect(err).NotTo(HaveOccurred())
		Expect(found).To(BeTrue(), "OCIMachine %s through %s has no instanceId", m.GetName(), version)
		Expect(id).NotTo(BeEmpty())
		owner := metav1.GetControllerOf(&m)
		Expect(owner).NotTo(BeNil(), "OCIMachine %s has no controlling Machine", m.GetName())
		Expect(owner.Kind).To(Equal("Machine"))
		ids[owner.UID] = machineIdentity{infraUID: m.GetUID(), instanceID: id}
	}
	return ids
}
