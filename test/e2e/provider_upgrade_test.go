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
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	infrav2 "github.com/oracle/cluster-api-provider-oci/api/v1beta2"
	infrav3 "github.com/oracle/cluster-api-provider-oci/api/v1beta3"
	expinfrav2 "github.com/oracle/cluster-api-provider-oci/exp/api/v1beta2"
	expinfrav3 "github.com/oracle/cluster-api-provider-oci/exp/api/v1beta3"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/controllers/noderefutil"
	capi_e2e "sigs.k8s.io/cluster-api/test/e2e"
	"sigs.k8s.io/cluster-api/test/framework"
	"sigs.k8s.io/cluster-api/test/framework/clusterctl"
	"sigs.k8s.io/cluster-api/util"
	"sigs.k8s.io/cluster-api/util/labels/format"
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

var _ = Describe("CAPOCI provider upgrade", Label(providerUpgradeLabel), Serial, func() {
	It("preserves and scales a self-managed workload after migration to v1beta3 storage [DailyTests] [ProviderUpgrade]", func(ctx SpecContext) {
		scenario := newProviderUpgradeScenario(ctx, "oci-upgrade")
		By("Provisioning one kubeadm control plane and one worker with Phase 1")
		scenario.provision(ctx, "", clusterctl.ControlPlaneWaiters{})
		result := scenario.result
		Expect(result.MachineDeployments).To(HaveLen(1))
		mgmt := scenario.mgmt
		workers := scenario.intervals("wait-worker-nodes")
		workload := mgmt.GetWorkloadCluster(ctx, result.Cluster.Namespace, result.Cluster.Name)
		waitForNodes := func(count int) {
			framework.WaitForNodesReady(ctx, framework.WaitForNodesReadyInput{
				Lister: workload.GetClient(), KubernetesVersion: scenario.version, Count: count, WaitForNodesReady: workers,
			})
		}
		waitForNodes(2)
		before := machineIdentities(ctx, mgmt.GetClient(), result.Cluster, "v1beta2")
		Expect(before).To(HaveLen(2))

		scenario.upgrade(ctx)
		waitForInfraProvisioned(ctx, mgmt.GetClient(), result.Cluster, 2, workers...)
		for _, apiVersion := range []string{"v1beta1", "v1beta2", "v1beta3"} {
			Expect(machineIdentities(ctx, mgmt.GetClient(), result.Cluster, apiVersion)).To(Equal(before), "machine identity changed through %s", apiVersion)
		}

		By("Scaling the existing MachineDeployment and waiting for the new worker")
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

	It("preserves and scales an OCI Compute instance pool after migration to v1beta3 storage [DailyTests] [ProviderUpgrade]", func(ctx SpecContext) {
		scenario := newProviderUpgradeScenario(ctx, "pool-upgrade")
		By("Provisioning one kubeadm control plane and one OCI Compute pool worker with Phase 1")
		scenario.provision(ctx, "machine-pool", clusterctl.ControlPlaneWaiters{})
		result := scenario.result
		Expect(result.MachinePools).To(HaveLen(1))
		Expect(result.MachineDeployments).To(BeEmpty())
		pool := result.MachinePools[0]
		reader := scenario.mgmt.GetClient()
		poolKey := client.ObjectKey{Namespace: pool.Namespace, Name: pool.Spec.Template.Spec.InfrastructureRef.Name}
		memberSelector := client.MatchingLabels{
			clusterv1.ClusterNameLabel:     result.Cluster.Name,
			clusterv1.MachinePoolNameLabel: format.MustFormatValue(pool.Name),
		}
		workers := scenario.intervals("wait-machine-pool-nodes")
		workload := scenario.mgmt.GetWorkloadCluster(ctx, result.Cluster.Namespace, result.Cluster.Name)
		waitForNodes := func(count int) {
			framework.WaitForNodesReady(ctx, framework.WaitForNodesReadyInput{
				Lister: workload.GetClient(), KubernetesVersion: scenario.version, Count: count, WaitForNodesReady: workers,
			})
		}
		waitForNodes(2)

		legacyPool := &expinfrav2.OCIMachinePool{}
		legacyMembers := &expinfrav2.OCIMachinePoolMachineList{}
		Eventually(func(g Gomega) {
			g.Expect(reader.Get(ctx, poolKey, legacyPool)).To(Succeed())
			g.Expect(legacyPool.Spec.OCID).To(HaveValue(Not(BeEmpty())))
			g.Expect(legacyPool.Status.Ready).To(BeTrue())
			g.Expect(reader.List(ctx, legacyMembers, client.InNamespace(pool.Namespace), memberSelector)).To(Succeed())
			g.Expect(legacyMembers.Items).To(HaveLen(1))
			g.Expect(legacyMembers.Items[0].Spec.OCID).To(HaveValue(Not(BeEmpty())))
			g.Expect(legacyMembers.Items[0].Status.Ready).To(BeTrue())
		}, workers...).Should(Succeed())
		originalMember := &legacyMembers.Items[0]
		originalInstanceID := *originalMember.Spec.OCID
		originalMemberUID := originalMember.UID

		waitForPoolReady := func(count int) {
			Eventually(func(g Gomega) {
				nativePool := &expinfrav3.OCIMachinePool{}
				g.Expect(reader.Get(ctx, poolKey, nativePool)).To(Succeed())
				g.Expect(nativePool.DeletionTimestamp.IsZero()).To(BeTrue(), "pool %s is marked for deletion", nativePool.Name)
				g.Expect(nativePool.UID).To(Equal(legacyPool.UID))
				g.Expect(nativePool.Spec.OCID).To(Equal(legacyPool.Spec.OCID))
				g.Expect(nativePool.Status.Replicas).To(Equal(int32(count)))
				g.Expect(nativePool.Status.Ready).To(BeTrue())
				g.Expect(nativePool.Status.Initialization.Provisioned).To(HaveValue(BeTrue()))
				g.Expect(meta.IsStatusConditionTrue(nativePool.Status.Conditions, clusterv1.ReadyCondition)).To(BeTrue(), "pool conditions: %+v", nativePool.Status.Conditions)

				members := &expinfrav3.OCIMachinePoolMachineList{}
				g.Expect(reader.List(ctx, members, client.InNamespace(pool.Namespace), memberSelector)).To(Succeed())
				g.Expect(members.Items).To(HaveLen(count))
				instances := make(map[string]types.UID, count)
				for i := range members.Items {
					member := &members.Items[i]
					g.Expect(member.DeletionTimestamp.IsZero()).To(BeTrue(), "member %s is marked for deletion", member.Name)
					g.Expect(member.Spec.OCID).To(HaveValue(Not(BeEmpty())))
					g.Expect(member.Status.Initialization.Provisioned).To(HaveValue(BeTrue()))
					g.Expect(meta.IsStatusConditionTrue(member.Status.Conditions, clusterv1.ReadyCondition)).To(BeTrue(), "member %s conditions: %+v", member.Name, member.Status.Conditions)
					instances[*member.Spec.OCID] = member.UID
				}
				g.Expect(instances).To(HaveLen(count))
				g.Expect(instances).To(HaveKeyWithValue(originalInstanceID, originalMemberUID))
			}, workers...).Should(Succeed())
		}

		scenario.upgrade(ctx)
		By("Checking that the Compute instance pool and original member survived the upgrade")
		waitForPoolReady(1)
		waitForNodes(2)

		By("Scaling the existing OCI Compute instance pool to two workers")
		framework.ScaleMachinePoolAndWait(ctx, framework.ScaleMachinePoolAndWaitInput{
			ClusterProxy:              scenario.mgmt,
			Cluster:                   result.Cluster,
			Replicas:                  2,
			MachinePools:              result.MachinePools,
			WaitForMachinePoolToScale: workers,
		})
		waitForNodes(3)
		waitForPoolReady(2)
	})

	It("preserves and scales an OKE managed workload after migration to v1beta3 storage [DailyTests] [ProviderUpgrade]", func(ctx SpecContext) {
		scenario := newProviderUpgradeScenario(ctx, "oke-upgrade")
		By("Provisioning an OKE control plane and one managed worker with Phase 1")
		scenario.provision(ctx, "managed", clusterctl.ControlPlaneWaiters{
			WaitForControlPlaneInitialized: func(ctx context.Context, input clusterctl.ApplyCustomClusterTemplateAndWaitInput, result *clusterctl.ApplyCustomClusterTemplateAndWaitResult) {
				Eventually(func(g Gomega) {
					controlPlane := &infrav2.OCIManagedControlPlane{}
					key := client.ObjectKey{Namespace: result.Cluster.Namespace, Name: result.Cluster.Spec.ControlPlaneRef.Name}
					g.Expect(input.ClusterProxy.GetClient().Get(ctx, key, controlPlane)).To(Succeed())
					g.Expect(controlPlane.Status.Initialized).To(BeTrue())
				}, input.WaitForControlPlaneIntervals...).Should(Succeed())
			},
			// OCI manages control-plane machines outside the workload cluster.
			WaitForControlPlaneMachinesReady: func(context.Context, clusterctl.ApplyCustomClusterTemplateAndWaitInput, *clusterctl.ApplyCustomClusterTemplateAndWaitResult) {
			},
		})
		result := scenario.result
		Expect(result.MachinePools).To(HaveLen(1))
		pool := result.MachinePools[0]
		reader := scenario.mgmt.GetClient()
		namespace := result.Cluster.Namespace
		controlPlaneKey := client.ObjectKey{Namespace: namespace, Name: result.Cluster.Spec.ControlPlaneRef.Name}
		poolKey := client.ObjectKey{Namespace: namespace, Name: pool.Spec.Template.Spec.InfrastructureRef.Name}

		controlPlane := &infrav2.OCIManagedControlPlane{}
		Expect(reader.Get(ctx, controlPlaneKey, controlPlane)).To(Succeed())
		Expect(controlPlane.Spec.ID).To(HaveValue(Not(BeEmpty())))
		Expect(controlPlane.Status.Version).To(HaveValue(Not(BeEmpty())))
		nodePool := &expinfrav2.OCIManagedMachinePool{}
		Expect(reader.Get(ctx, poolKey, nodePool)).To(Succeed())
		Expect(nodePool.Spec.ID).To(HaveValue(Not(BeEmpty())))
		workers := scenario.intervals("wait-machine-pool-nodes")
		workloadReader := func() client.Reader {
			return scenario.mgmt.GetWorkloadCluster(ctx, namespace, result.Cluster.Name).GetClient()
		}
		waitForReadyManagedNodes(ctx, workloadReader, 1, workers...)

		scenario.upgrade(ctx)
		By("Verifying the native status and existing OKE resources after the CAPOCI upgrade")
		Eventually(func(g Gomega) {
			nativeControlPlane := &infrav3.OCIManagedControlPlane{}
			g.Expect(reader.Get(ctx, controlPlaneKey, nativeControlPlane)).To(Succeed())
			g.Expect(nativeControlPlane.Spec.ID).To(Equal(controlPlane.Spec.ID))
			g.Expect(nativeControlPlane.Spec.Version).To(Equal(controlPlane.Spec.Version))
			g.Expect(nativeControlPlane.Status.Version).To(Equal(controlPlane.Status.Version))
			g.Expect(nativeControlPlane.Status.Initialization.ControlPlaneInitialized).To(HaveValue(BeTrue()))
			g.Expect(meta.IsStatusConditionTrue(nativeControlPlane.Status.Conditions, clusterv1.AvailableCondition)).To(BeTrue())

			nativePool := &expinfrav3.OCIManagedMachinePool{}
			g.Expect(reader.Get(ctx, poolKey, nativePool)).To(Succeed())
			g.Expect(nativePool.Spec.ID).To(Equal(nodePool.Spec.ID))
			g.Expect(nativePool.Status.Initialization.Provisioned).To(HaveValue(BeTrue()))
		}, workers...).Should(Succeed())
		waitForReadyManagedNodes(ctx, workloadReader, 1, workers...)

		By("Scaling the existing OKE managed node pool to two workers")
		framework.ScaleMachinePoolAndWait(ctx, framework.ScaleMachinePoolAndWaitInput{
			ClusterProxy:              scenario.mgmt,
			Cluster:                   result.Cluster,
			Replicas:                  2,
			MachinePools:              result.MachinePools,
			WaitForMachinePoolToScale: workers,
		})
		waitForReadyManagedNodes(ctx, workloadReader, 2, workers...)
		scaledPool := &expinfrav3.OCIManagedMachinePool{}
		Expect(reader.Get(ctx, poolKey, scaledPool)).To(Succeed())
		Expect(scaledPool.Spec.ID).To(Equal(nodePool.Spec.ID))
	})
})

type providerUpgradeScenario struct {
	config    *clusterctl.E2EConfig
	repo      string
	mgmt      framework.ClusterProxy
	name      string
	namespace string
	version   string
	artifacts string
	logs      string
	result    *clusterctl.ApplyClusterTemplateAndWaitResult
}

const providerUpgradeSpec = "provider-upgrade"

func newProviderUpgradeScenario(ctx SpecContext, prefix string) *providerUpgradeScenario {
	name := prefix + "-" + util.RandomString(6)
	config, repo := providerUpgradeRepository(ctx, name)
	config.ManagementClusterName = name
	scheme := initScheme()
	Expect(infrav3.AddToScheme(scheme)).To(Succeed())
	Expect(expinfrav3.AddToScheme(scheme)).To(Succeed())
	provider, mgmt := setupBootstrapCluster(config, scheme, false)
	// Keep the management cluster if workload cleanup fails so OCI finalizers can retry.
	workloadClean := true
	DeferCleanup(func() {
		if !skipCleanup && workloadClean {
			tearDown(provider, mgmt)
		}
	})

	artifacts := filepath.Join(artifactFolder, name)
	scenario := &providerUpgradeScenario{
		config: config, repo: repo, mgmt: mgmt, name: name,
		version:   config.MustGetVariable(capi_e2e.KubernetesVersion),
		artifacts: artifacts,
		logs:      filepath.Join(artifacts, "clusters", name),
		result:    &clusterctl.ApplyClusterTemplateAndWaitResult{},
	}
	By("Installing Phase 1 with v1beta2 storage")
	controllers := scenario.intervals("wait-controllers")
	clusterctl.InitManagementClusterAndWatchControllerLogs(ctx, clusterctl.InitManagementClusterAndWatchControllerLogsInput{
		ClusterProxy:            mgmt,
		ClusterctlConfigPath:    repo,
		InfrastructureProviders: []string{"oci:" + bridgeVersion},
		LogFolder:               scenario.logs,
	}, controllers...)
	waitForCAPOCIStorage(ctx, mgmt.GetClient(), "v1beta2", controllers)

	ns, cancel, err := setupSpecNamespace(ctx, name, mgmt, artifacts)
	Expect(err).NotTo(HaveOccurred())
	scenario.namespace = ns.Name
	workloadClean = false
	DeferCleanup(func(cleanupCtx SpecContext) {
		dumpSpecResourcesAndCleanup(cleanupCtx, cleanupInput{
			SpecName: providerUpgradeSpec, ClusterProxy: mgmt, ClusterctlConfigPath: repo,
			ArtifactFolder: artifacts, Namespace: ns, CancelWatches: cancel,
			Cluster: scenario.result.Cluster, IntervalsGetter: config.GetIntervals, SkipCleanup: skipCleanup,
		})
		workloadClean = true
	})
	return scenario
}

func (s *providerUpgradeScenario) intervals(key string) []interface{} {
	return s.config.GetIntervals(providerUpgradeSpec, key)
}

func (s *providerUpgradeScenario) provision(ctx SpecContext, flavor string, waiters clusterctl.ControlPlaneWaiters) {
	input := clusterctl.ApplyClusterTemplateAndWaitInput{
		ClusterProxy: s.mgmt,
		ConfigCluster: clusterctl.ConfigClusterInput{
			ClusterctlConfigPath:     s.repo,
			KubeconfigPath:           s.mgmt.GetKubeconfigPath(),
			LogFolder:                s.logs,
			InfrastructureProvider:   "oci:" + bridgeVersion,
			Namespace:                s.namespace,
			ClusterName:              s.name,
			Flavor:                   flavor,
			KubernetesVersion:        s.version,
			ControlPlaneMachineCount: ptr.To[int64](1),
			WorkerMachineCount:       ptr.To[int64](1),
		},
		WaitForClusterIntervals:      s.intervals("wait-cluster"),
		WaitForControlPlaneIntervals: s.intervals("wait-control-plane"),
		WaitForMachineDeployments:    s.intervals("wait-worker-nodes"),
		WaitForMachinePools:          s.intervals("wait-machine-pool-nodes"),
		ControlPlaneWaiters:          waiters,
	}
	if flavor == "machine-pool" {
		input.CNIManifestPath = s.config.MustGetVariable(capi_e2e.CNIPath)
	}
	clusterctl.ApplyClusterTemplateAndWait(ctx, input, s.result)
}

func (s *providerUpgradeScenario) upgrade(ctx SpecContext) {
	By("Upgrading only CAPOCI while observing legacy admission")
	controllers := s.intervals("wait-controllers")
	observeLegacyAdmissionDuringUpgrade(ctx, s.mgmt.GetClient(), s.namespace, s.artifacts, controllers, func() {
		clusterctl.UpgradeManagementClusterAndWait(ctx, clusterctl.UpgradeManagementClusterAndWaitInput{
			ClusterProxy:            s.mgmt,
			ClusterctlConfigPath:    s.repo,
			InfrastructureProviders: []string{"oci:" + candidateVersion},
			LogFolder:               s.logs,
		}, controllers...)
	})
	waitForCAPOCIStorage(ctx, s.mgmt.GetClient(), "v1beta3", controllers)
}

func waitForReadyManagedNodes(ctx context.Context, getReader func() client.Reader, count int, intervals ...interface{}) {
	var reader client.Reader
	Eventually(func(g Gomega) {
		if reader == nil {
			reader = getReader()
		}
		nodes := &corev1.NodeList{}
		err := reader.List(ctx, nodes)
		if err != nil && (apierrors.IsUnauthorized(err) || strings.Contains(strings.ToLower(err.Error()), "unauthorized")) {
			reader = nil
		}
		g.Expect(err).To(Succeed())
		g.Expect(nodes.Items).To(HaveLen(count))
		for i := range nodes.Items {
			node := &nodes.Items[i]
			g.Expect(noderefutil.IsNodeReady(node)).To(BeTrue(), "node %s", node.Name)
		}
	}, intervals...).Should(Succeed())
}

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
				{SourcePath: filepath.Join(dir, "cluster-template-machine-pool.yaml"), TargetName: "cluster-template-machine-pool.yaml"},
				{SourcePath: filepath.Join(dir, "cluster-template-managed.yaml"), TargetName: "cluster-template-managed.yaml"},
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
		g.Expect(migrated).To(ConsistOf(
			"OCICluster", "OCIClusterTemplate", "OCIMachine", "OCIMachineTemplate",
			"OCIManagedCluster", "OCIManagedClusterTemplate", "OCIManagedControlPlane", "OCIManagedControlPlaneTemplate",
			"OCIMachinePool", "OCIMachinePoolMachine", "OCIManagedMachinePool", "OCIManagedMachinePoolTemplate", "OCIVirtualMachinePool",
		))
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
