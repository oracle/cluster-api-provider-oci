//go:build integration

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

package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	. "github.com/onsi/gomega"
	v3 "github.com/oracle/cluster-api-provider-oci/api/v1beta3"
	testenv "github.com/oracle/cluster-api-provider-oci/internal/test/envtest"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	utilconversion "sigs.k8s.io/cluster-api/util/conversion"
	"sigs.k8s.io/controller-runtime/pkg/client"
	controllerenvtest "sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	crconversion "sigs.k8s.io/controller-runtime/pkg/webhook/conversion"
)

// Exercise both served spokes against the released v1beta3 storage configuration.
func TestV1Beta3ConversionBridge(t *testing.T) {
	g := NewWithT(t)
	repositoryRoot, err := filepath.Abs(filepath.Join("..", ".."))
	g.Expect(err).NotTo(HaveOccurred())
	definitions, err := renderedCAPOCICRDs(repositoryRoot)
	g.Expect(err).NotTo(HaveOccurred(), "run make kustomize before integration tests")
	kinds := []string{}
	for _, crd := range definitions {
		// Envtest auto-wires conversion; assert the real rendered configuration first.
		if strings.HasSuffix(crd.Spec.Names.Kind, "Template") && crd.Spec.Names.Kind != "OCIClusterTemplate" {
			g.Expect(crd.Spec.Conversion).To(BeNil(), crd.Name)
			g.Expect(crd.Annotations["cert-manager.io/inject-ca-from"]).To(BeEmpty(), crd.Name)
		} else {
			g.Expect(crd.Spec.Conversion).NotTo(BeNil(), crd.Name)
			g.Expect(crd.Spec.Conversion.Strategy).To(Equal(apiextensionsv1.WebhookConverter), crd.Name)
			g.Expect(crd.Spec.Conversion.Webhook.ClientConfig.Service.Path).To(HaveValue(Equal("/convert")))
			g.Expect(crd.Annotations["cert-manager.io/inject-ca-from"]).NotTo(BeEmpty(), crd.Name)
		}
		g.Expect(crd.Labels["cluster.x-k8s.io/v1beta2"]).To(BeEmpty())
		storage := []string{}
		for i := range crd.Spec.Versions {
			version := &crd.Spec.Versions[i]
			if version.Storage {
				storage = append(storage, version.Name)
			}
			if version.Name == "v1beta3" {
				g.Expect(version.Served).To(BeTrue(), crd.Name)
				g.Expect(version.Storage).To(BeTrue(), crd.Name)
				kinds = append(kinds, crd.Spec.Names.Kind)
			}
		}
		if crd.Spec.Names.Kind == "OCIClusterIdentity" {
			g.Expect(storage).To(Equal([]string{"v1beta2"}), crd.Name)
		} else {
			g.Expect(storage).To(Equal([]string{"v1beta3"}), crd.Name)
		}
	}
	g.Expect(definitions).To(HaveLen(14))
	g.Expect(kinds).To(HaveLen(13))
	scheme := integrationScheme()
	isolated, err := testenv.Start(testContext, testenv.Options{
		Scheme: scheme,
		CRDs:   definitions,
		SetupManager: func(_ context.Context, mgr manager.Manager) error {
			mgr.GetWebhookServer().Register("/convert", crconversion.NewWebhookHandler(mgr.GetScheme(), mgr.GetConverterRegistry()))
			return nil
		},
	})
	g.Expect(err).NotTo(HaveOccurred())
	t.Cleanup(func() { g.Expect(isolated.Stop()).To(Succeed()) })
	g.Eventually(func() error {
		return isolated.GetWebhookServer().StartedChecker()(&http.Request{})
	}, 10*time.Second, 50*time.Millisecond).Should(Succeed())
	apiClient, err := client.New(isolated.Config, client.Options{Scheme: scheme})
	g.Expect(err).NotTo(HaveOccurred())
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "conversion-bridge-"}}
	g.Expect(apiClient.Create(testContext, namespace)).To(Succeed())
	for index, kind := range kinds {
		t.Run(kind, func(t *testing.T) {
			g := NewWithT(t)
			name := fmt.Sprintf("object-%d", index)
			source := bridgeObject(kind, "v1beta3", namespace.Name, name)
			source.Object["status"] = bridgeStatus(kind, true, "Forged")
			if strings.HasSuffix(kind, "Template") {
				g.Expect(unstructured.SetNestedMap(source.Object, map[string]any{}, "spec", "template", "metadata")).To(Succeed())
			}
			g.Expect(apiClient.Create(testContext, source)).To(Succeed())
			key := client.ObjectKeyFromObject(source)
			uid := source.GetUID()
			current := bridgeObject(kind, "v1beta3", namespace.Name, name)
			g.Expect(apiClient.Get(testContext, key, current)).To(Succeed())
			if strings.HasSuffix(kind, "Template") {
				for _, version := range []string{"v1beta1", "v1beta2"} {
					t.Run(version+"/template-metadata", func(t *testing.T) {
						testLegacyTemplateMetadata(t, apiClient, kind, version, namespace.Name, name)
					})
				}
				originalGeneration := current.GetGeneration()
				g.Expect(unstructured.SetNestedStringMap(current.Object, map[string]string{"team": "platform", "edited": "true"}, "spec", "template", "metadata", "labels")).To(Succeed())
				g.Expect(unstructured.SetNestedStringMap(current.Object, map[string]string{"change": "metadata-only"}, "spec", "template", "metadata", "annotations")).To(Succeed())
				g.Expect(apiClient.Update(testContext, current)).To(Succeed())
				g.Expect(apiClient.Get(testContext, key, current)).To(Succeed())
				g.Expect(current.GetGeneration()).To(Equal(originalGeneration + 1))
				for _, version := range []string{"v1beta1", "v1beta2"} {
					oldView := bridgeObject(kind, version, namespace.Name, name)
					g.Expect(apiClient.Get(testContext, key, oldView)).To(Succeed())
					annotations := oldView.GetAnnotations()
					if annotations == nil {
						annotations = map[string]string{}
					}
					annotations[clusterv1.PausedAnnotation] = ""
					annotations["ordinary"] = "updated"
					oldView.SetAnnotations(annotations)
					g.Expect(apiClient.Update(testContext, oldView)).To(Succeed())
					g.Expect(apiClient.Get(testContext, key, current)).To(Succeed())
					team, _, err := unstructured.NestedString(current.Object, "spec", "template", "metadata", "labels", "team")
					g.Expect(err).NotTo(HaveOccurred())
					g.Expect(team).To(Equal("platform"))
					if kind == "OCIMachineTemplate" {
						value, _, err := unstructured.NestedString(current.Object, "spec", "template", "spec", "metadata", "provider-boot")
						g.Expect(err).NotTo(HaveOccurred())
						g.Expect(value).To(Equal("retained"))
					}

					g.Expect(current.GetUID()).To(Equal(uid))
					beforeClear := current.GetGeneration()
					g.Expect(apiClient.Get(testContext, key, oldView)).To(Succeed())
					unstructured.RemoveNestedField(oldView.Object, "spec", "template", "metadata", "annotations")
					g.Expect(apiClient.Update(testContext, oldView)).To(Succeed())
					g.Expect(apiClient.Get(testContext, key, current)).To(Succeed())
					annotations, _, err = unstructured.NestedStringMap(current.Object, "spec", "template", "metadata", "annotations")
					g.Expect(err).NotTo(HaveOccurred())
					g.Expect(annotations).To(BeEmpty())
					// The first clearing changes spec; the second is already empty.
					if version == "v1beta1" {
						g.Expect(current.GetGeneration()).To(Equal(beforeClear + 1))
					}
				}
			} else {
				parentPool := kind == "OCIMachinePool" || kind == "OCIManagedMachinePool" || kind == "OCIVirtualMachinePool"
				expectBridgeMilestone(g, current, kind, false)
				for _, version := range []string{"v1beta1", "v1beta2"} {
					view := bridgeObject(kind, version, namespace.Name, name)
					g.Expect(apiClient.Get(testContext, key, view)).To(Succeed())
					fake := bridgeObject(kind, "v1beta3", namespace.Name, name)
					fake.Object["status"] = bridgeStatus(kind, true, "Forged")
					if parentPool {
						// Legacy pool conversions rely on the provisioning backup.
						// Protection against annotation edits is a follow-up.
						unstructured.RemoveNestedField(fake.Object, "status", "initialization")
					}
					if kind == "OCIManagedControlPlane" && version == "v1beta1" {
						// v1beta1 add-on status uses an annotation backup.
						// Provisioning must still ignore a fabricated milestone.
						unstructured.RemoveNestedField(fake.Object, "status", "addonStatus")
					}
					raw, err := json.Marshal(fake.Object)
					g.Expect(err).NotTo(HaveOccurred())
					view.SetAnnotations(map[string]string{clusterv1.PausedAnnotation: "", utilconversion.DataAnnotation: string(raw)})
					g.Expect(apiClient.Update(testContext, view)).To(Succeed())
					g.Expect(apiClient.Get(testContext, key, current)).To(Succeed())
					expectBridgeMilestone(g, current, kind, false)
					addon, _, err := unstructured.NestedMap(current.Object, "status", "addonStatus")
					g.Expect(err).NotTo(HaveOccurred())
					g.Expect(addon).To(BeEmpty())
				}
				// /status discards the attempted metadata write. Legacy reads
				// must preserve the milestone and add-on observations.
				current.Object["status"] = bridgeStatus(kind, true, "Observed")
				annotations := current.GetAnnotations()
				if annotations == nil {
					annotations = map[string]string{}
				}
				annotations["status-only"] = "discarded"
				current.SetAnnotations(annotations)
				g.Expect(apiClient.Status().Update(testContext, current)).To(Succeed())
				g.Expect(apiClient.Get(testContext, key, current)).To(Succeed())
				expectBridgeMilestone(g, current, kind, true)
				g.Expect(current.GetAnnotations()["status-only"]).To(BeEmpty())
				for _, version := range []string{"v1beta1", "v1beta2"} {
					oldView := bridgeObject(kind, version, namespace.Name, name)
					g.Expect(apiClient.Get(testContext, key, oldView)).To(Succeed())
					snapshot := &unstructured.Unstructured{}
					g.Expect(json.Unmarshal([]byte(oldView.GetAnnotations()[utilconversion.DataAnnotation]), &snapshot.Object)).To(Succeed())
					expectBridgeMilestone(g, snapshot, kind, true)
					forged := bridgeObject(kind, "v1beta3", namespace.Name, name)
					snapshotStatus := bridgeStatus(kind, false, "Forged")
					if kind == "OCIManagedControlPlane" && version == "v1beta1" {
						// Add-on observations round-trip through the legacy snapshot.
						snapshotStatus["addonStatus"] = bridgeStatus(kind, true, "Observed")["addonStatus"]
					}
					forged.Object["status"] = snapshotStatus
					raw, err := json.Marshal(forged.Object)
					g.Expect(err).NotTo(HaveOccurred())
					oldView.SetAnnotations(map[string]string{clusterv1.PausedAnnotation: "", utilconversion.DataAnnotation: string(raw), "ordinary": "updated"})
					g.Expect(apiClient.Update(testContext, oldView)).To(Succeed())
					g.Expect(apiClient.Get(testContext, key, current)).To(Succeed())
					expectBridgeMilestone(g, current, kind, true)
					conditions, _, err := unstructured.NestedSlice(current.Object, "status", "conditions")
					g.Expect(err).NotTo(HaveOccurred())
					g.Expect(conditions).To(HaveLen(1))
					g.Expect(conditions[0].(map[string]interface{})["reason"]).To(Equal("Observed"))
					if kind == "OCIManagedControlPlane" {
						version, _, err := unstructured.NestedString(current.Object, "status", "addonStatus", "cni", "currentlyInstalledVersion")
						g.Expect(err).NotTo(HaveOccurred())
						g.Expect(version).To(Equal("Observed"))
					}
					g.Expect(current.GetUID()).To(Equal(uid))
					// Legacy status updates retain the recorded milestone.
					g.Expect(apiClient.Get(testContext, key, oldView)).To(Succeed())
					if kind == "OCICluster" || kind == "OCIManagedCluster" {
						g.Expect(unstructured.SetNestedStringMap(oldView.Object, map[string]string{"placement": "edited"}, "status", "failureDomains", "ad-1", "attributes")).To(Succeed())
					}
					g.Expect(apiClient.Status().Update(testContext, oldView)).To(Succeed())
					g.Expect(apiClient.Get(testContext, key, current)).To(Succeed())
					expectBridgeMilestone(g, current, kind, true)
					if kind == "OCICluster" || kind == "OCIManagedCluster" {
						domains, _, err := unstructured.NestedSlice(current.Object, "status", "failureDomains")
						g.Expect(err).NotTo(HaveOccurred())
						g.Expect(domains).To(HaveLen(1))
						g.Expect(domains[0].(map[string]interface{})["attributes"]).To(Equal(map[string]interface{}{"placement": "edited"}))
					}
					// Create through each old API strips supplied typed status.
					draft := bridgeObject(kind, version, namespace.Name, name+"-"+version)
					draft.Object["status"] = map[string]interface{}{"ready": true, "initialized": true, "v1beta2": map[string]interface{}{"initialization": map[string]interface{}{"provisioned": true, "controlPlaneInitialized": true}}}
					forged.Object["status"] = bridgeStatus(kind, true, "Forged")
					if parentPool {
						unstructured.RemoveNestedField(forged.Object, "status", "initialization")
					}
					raw, err = json.Marshal(forged.Object)
					g.Expect(err).NotTo(HaveOccurred())
					draft.SetAnnotations(map[string]string{clusterv1.PausedAnnotation: "", utilconversion.DataAnnotation: string(raw)})
					g.Expect(apiClient.Create(testContext, draft)).To(Succeed())
					created := bridgeObject(kind, "v1beta3", namespace.Name, draft.GetName())
					g.Expect(apiClient.Get(testContext, client.ObjectKeyFromObject(draft), created)).To(Succeed())
					expectBridgeMilestone(g, created, kind, false)
					addonStatus, _, err := unstructured.NestedMap(created.Object, "status", "addonStatus")
					g.Expect(err).NotTo(HaveOccurred())
					g.Expect(addonStatus).To(BeEmpty())
				}
			}
			for _, version := range []string{"v1beta1", "v1beta2", "v1beta3"} {
				list := &unstructured.UnstructuredList{}
				list.SetGroupVersionKind(schema.GroupVersionKind{Group: v3.GroupVersion.Group, Version: version, Kind: kind + "List"})
				g.Expect(apiClient.List(testContext, list, client.InNamespace(namespace.Name))).To(Succeed())
				g.Expect(list.Items).NotTo(BeEmpty())
			}
		})
	}
}

func TestLegacyTemplateMetadataCanBeRecreatedThroughStorageAPI(t *testing.T) {
	g := NewWithT(t)
	repositoryRoot, err := filepath.Abs(filepath.Join("..", ".."))
	g.Expect(err).NotTo(HaveOccurred())
	definitions, err := renderedCAPOCICRDs(repositoryRoot)
	g.Expect(err).NotTo(HaveOccurred(), "run make kustomize before integration tests")
	var templates []*apiextensionsv1.CustomResourceDefinition
	for _, crd := range definitions {
		if strings.HasSuffix(crd.Spec.Names.Kind, "Template") && crd.Spec.Conversion == nil {
			templates = append(templates, crd)
		}
	}
	g.Expect(templates).To(HaveLen(4))

	// Keep the rendered default conversion strategy. The CAPOCI envtest helper
	// installs conversion webhooks and would omit empty metadata during conversion.
	isolated := &controllerenvtest.Environment{
		CRDInstallOptions: controllerenvtest.CRDInstallOptions{CRDs: templates},
	}
	config, err := isolated.Start()
	g.Expect(err).NotTo(HaveOccurred())
	t.Cleanup(func() { g.Expect(isolated.Stop()).To(Succeed()) })
	apiClient, err := client.New(config, client.Options{})
	g.Expect(err).NotTo(HaveOccurred())

	sourceNamespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "move-source"}}
	targetNamespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "move-target"}}
	g.Expect(apiClient.Create(testContext, sourceNamespace)).To(Succeed())
	g.Expect(apiClient.Create(testContext, targetNamespace)).To(Succeed())
	for _, crd := range templates {
		kind := crd.Spec.Names.Kind
		for _, version := range []string{"v1beta1", "v1beta2"} {
			t.Run(kind+"/"+version, func(t *testing.T) {
				g := NewWithT(t)
				name := "empty-metadata-" + version
				legacy := bridgeObject(kind, version, sourceNamespace.Name, name)
				g.Expect(unstructured.SetNestedMap(legacy.Object, map[string]any{}, "spec", "template", "metadata")).To(Succeed())
				g.Expect(apiClient.Create(testContext, legacy)).To(Succeed())

				// clusterctl move reads and recreates the spec via the storage API.
				stored := bridgeObject(kind, "v1beta3", sourceNamespace.Name, name)
				g.Expect(apiClient.Get(testContext, client.ObjectKeyFromObject(legacy), stored)).To(Succeed())
				metadata, found, err := unstructured.NestedMap(stored.Object, "spec", "template", "metadata")
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(found).To(BeTrue())
				g.Expect(metadata).To(BeEmpty())

				recreated := bridgeObject(kind, "v1beta3", targetNamespace.Name, name)
				recreated.Object["spec"] = stored.Object["spec"]
				g.Expect(apiClient.Create(testContext, recreated)).To(Succeed())
			})
		}
	}
}

func TestLegacyControlPlaneAddonStatus(t *testing.T) {
	g := NewWithT(t)
	c, err := client.New(testEnvironment.Config, client.Options{Scheme: testEnvironment.GetScheme()})
	g.Expect(err).NotTo(HaveOccurred())
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "legacy-addon-status-"}}
	g.Expect(c.Create(testContext, namespace)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, namespace) })

	addon := func(version string) map[string]interface{} {
		return map[string]interface{}{"cni": map[string]interface{}{"currentlyInstalledVersion": version}}
	}
	for index, tc := range []struct {
		name, snapshotVersion, wantVersion string
		typedStatus                        map[string]interface{}
		preBridgeWriter                    bool
	}{
		{name: "old writer with zero status", preBridgeWriter: true, wantVersion: "1.0"},
		{name: "v2 snapshot", snapshotVersion: "v1beta2", wantVersion: "1.0"},
		{name: "unversioned legacy snapshot", wantVersion: "1.0"},
		{name: "typed replacement", snapshotVersion: "v1beta2", typedStatus: addon("2.0"), wantVersion: "2.0"},
		{name: "typed clear", snapshotVersion: "v1beta2", typedStatus: map[string]interface{}{}},
		{name: "v3 snapshot with untrusted status", snapshotVersion: "v1beta3", wantVersion: "1.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			controlPlane := bridgeObject("OCIManagedControlPlane", "v1beta2", namespace.Name, fmt.Sprintf("control-plane-%d", index))
			g.Expect(c.Create(testContext, controlPlane)).To(Succeed())
			t.Cleanup(func() { deleteAndIgnoreNotFound(t, controlPlane) })
			key := client.ObjectKeyFromObject(controlPlane)
			controlPlane.Object["status"] = map[string]interface{}{"addonStatus": addon("1.0")}
			g.Expect(c.Status().Update(testContext, controlPlane)).To(Succeed())

			version := "v1beta1"
			if tc.typedStatus != nil {
				version = "v1beta2"
			}
			legacy := bridgeObject(controlPlane.GetKind(), version, namespace.Name, controlPlane.GetName())
			g.Expect(c.Get(testContext, key, legacy)).To(Succeed())
			if tc.typedStatus != nil {
				g.Expect(unstructured.SetNestedMap(legacy.Object, tc.typedStatus, "status", "addonStatus")).To(Succeed())
			} else if tc.preBridgeWriter {
				var snapshot map[string]interface{}
				g.Expect(json.Unmarshal([]byte(legacy.GetAnnotations()[utilconversion.DataAnnotation]), &snapshot)).To(Succeed())
				version, _, err := unstructured.NestedString(snapshot, "status", "addonStatus", "cni", "currentlyInstalledVersion")
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(version).To(Equal("1.0"))
				legacy.Object["status"] = map[string]interface{}{"ready": false, "initialized": false}
			} else {
				snapshotVersion := "1.0"
				if tc.snapshotVersion == "v1beta3" {
					snapshotVersion = "9.9"
				}
				snapshot := map[string]interface{}{"status": map[string]interface{}{"addonStatus": addon(snapshotVersion)}}
				if tc.snapshotVersion != "" {
					snapshot["apiVersion"] = v3.GroupVersion.Group + "/" + tc.snapshotVersion
				}
				raw, err := json.Marshal(snapshot)
				g.Expect(err).NotTo(HaveOccurred())
				annotations := legacy.GetAnnotations()
				annotations[utilconversion.DataAnnotation] = string(raw)
				legacy.SetAnnotations(annotations)
				g.Expect(unstructured.SetNestedField(legacy.Object, true, "status", "ready")).To(Succeed())
			}
			g.Expect(c.Status().Update(testContext, legacy)).To(Succeed())

			g.Expect(c.Get(testContext, key, controlPlane)).To(Succeed())
			version, found, err := unstructured.NestedString(controlPlane.Object, "status", "addonStatus", "cni", "currentlyInstalledVersion")
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(found).To(Equal(tc.wantVersion != ""))
			g.Expect(version).To(Equal(tc.wantVersion))
		})
	}
}

func TestMachineMetadataRoundTripsWithoutDuplicatingUserData(t *testing.T) {
	g := NewWithT(t)
	c, err := client.New(testEnvironment.Config, client.Options{Scheme: integrationScheme()})
	g.Expect(err).NotTo(HaveOccurred())
	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "machine-metadata-"}}
	g.Expect(c.Create(testContext, ns)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, ns) })

	for _, version := range []string{"v1beta1", "v1beta2"} {
		t.Run(version, func(t *testing.T) {
			g := NewWithT(t)
			machine := bridgeObject("OCIMachine", version, ns.Name, "machine-"+version)
			metadata := map[string]string{"user_data": strings.Repeat("a", 120*1024), "hostname": "original"}
			g.Expect(unstructured.SetNestedStringMap(machine.Object, metadata, "spec", "metadata")).To(Succeed())
			applied, err := json.Marshal(machine.Object)
			g.Expect(err).NotTo(HaveOccurred())
			annotations := machine.GetAnnotations()
			annotations[corev1.LastAppliedConfigAnnotation] = string(applied)
			machine.SetAnnotations(annotations)
			g.Expect(c.Create(testContext, machine)).To(Succeed())
			key := client.ObjectKeyFromObject(machine)
			g.Expect(c.Get(testContext, key, machine)).To(Succeed())

			// A full spec snapshot would push this patch past the annotation size limit.
			before := machine.DeepCopy()
			annotations = machine.GetAnnotations()
			note := strings.Repeat("b", 32*1024)
			annotations["example.com/note"] = note
			machine.SetAnnotations(annotations)
			g.Expect(c.Patch(testContext, machine, client.MergeFrom(before))).To(Succeed())
			g.Expect(c.Get(testContext, key, machine)).To(Succeed())
			g.Expect(machine.GetAnnotations()).NotTo(HaveKey(utilconversion.DataAnnotation))
			got, _, err := unstructured.NestedStringMap(machine.Object, "spec", "metadata")
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(got).To(Equal(metadata))
			stored := &v3.OCIMachine{}
			g.Expect(c.Get(testContext, key, stored)).To(Succeed())
			g.Expect(stored.Spec.Metadata).To(Equal(metadata))
			g.Expect(stored.Annotations).To(HaveKeyWithValue("example.com/note", note))
			g.Expect(stored.Annotations).To(HaveKeyWithValue(corev1.LastAppliedConfigAnnotation, string(applied)))
			g.Expect(stored.Annotations).NotTo(HaveKey(utilconversion.DataAnnotation))

			before = machine.DeepCopy()
			metadata["hostname"] = "edited"
			g.Expect(unstructured.SetNestedStringMap(machine.Object, metadata, "spec", "metadata")).To(Succeed())
			g.Expect(c.Patch(testContext, machine, client.MergeFrom(before))).To(Succeed())
			g.Expect(c.Get(testContext, key, stored)).To(Succeed())
			g.Expect(stored.Spec.Metadata).To(Equal(metadata))

			before = machine.DeepCopy()
			unstructured.RemoveNestedField(machine.Object, "spec", "metadata")
			g.Expect(c.Patch(testContext, machine, client.MergeFrom(before))).To(Succeed())
			stored = &v3.OCIMachine{}
			g.Expect(c.Get(testContext, key, stored)).To(Succeed())
			g.Expect(stored.Spec.Metadata).To(BeEmpty())
		})
	}
}

func TestLargeOKEAddonConfigurationThroughAdmission(t *testing.T) {
	g := NewWithT(t)
	c, err := client.New(testEnvironment.Config, client.Options{Scheme: integrationScheme()})
	g.Expect(err).NotTo(HaveOccurred())
	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "large-oke-addons-"}}
	g.Expect(c.Create(testContext, ns)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, ns) })
	addons := []interface{}{map[string]interface{}{"name": "example", "configurations": []interface{}{map[string]interface{}{"key": "config", "value": strings.Repeat("x", 140000)}}}}
	for _, version := range []string{"v1beta2", "v1beta3"} {
		t.Run(version, func(t *testing.T) {
			g := NewWithT(t)
			object := bridgeObject("OCIManagedControlPlane", version, ns.Name, "large-"+version)
			g.Expect(unstructured.SetNestedSlice(object.Object, addons, "spec", "addons")).To(Succeed())
			applied, err := json.Marshal(object.Object)
			g.Expect(err).NotTo(HaveOccurred())
			annotations := object.GetAnnotations()
			annotations[corev1.LastAppliedConfigAnnotation] = string(applied)
			object.SetAnnotations(annotations)
			g.Expect(c.Create(testContext, object)).To(Succeed())
			for _, viewVersion := range []string{"v1beta2", "v1beta3"} {
				view := bridgeObject(object.GetKind(), viewVersion, ns.Name, object.GetName())
				g.Expect(c.Get(testContext, client.ObjectKeyFromObject(object), view)).To(Succeed())
				got, _, err := unstructured.NestedSlice(view.Object, "spec", "addons")
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(got).To(Equal(addons))
				g.Expect(view.GetAnnotations()).NotTo(HaveKey(utilconversion.DataAnnotation))
				options, _, err := unstructured.NestedSlice(view.Object, "spec", "clusterPodNetworkOptions")
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(options).To(ContainElement(HaveKeyWithValue("cniType", "OCI_VCN_IP_NATIVE")))
			}
		})
	}
}

func testLegacyTemplateMetadata(t *testing.T, apiClient client.Client, kind, version, namespace, name string) {
	t.Helper()
	labels := map[string]interface{}{"team": "platform"}
	annotations := map[string]interface{}{"example.com/owner": "infra"}
	for _, tc := range []struct {
		name     string
		metadata map[string]interface{}
	}{
		{name: "omitted"},
		{name: "empty", metadata: map[string]interface{}{}},
		{name: "populated", metadata: map[string]interface{}{"labels": labels, "annotations": annotations}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			object := bridgeObject(kind, version, namespace, name+"-"+version+"-"+tc.name)
			if tc.metadata == nil {
				unstructured.RemoveNestedField(object.Object, "spec", "template", "metadata")
			} else {
				g.Expect(unstructured.SetNestedMap(object.Object, tc.metadata, "spec", "template", "metadata")).To(Succeed())
			}
			g.Expect(apiClient.Create(testContext, object)).To(Succeed())

			for _, readVersion := range []string{"v1beta3", version} {
				read := bridgeObject(kind, readVersion, namespace, object.GetName())
				g.Expect(apiClient.Get(testContext, client.ObjectKeyFromObject(object), read)).To(Succeed())
				metadata, _, err := unstructured.NestedMap(read.Object, "spec", "template", "metadata")
				g.Expect(err).NotTo(HaveOccurred())
				if len(tc.metadata) == 0 {
					g.Expect(metadata).To(BeEmpty())
				} else {
					g.Expect(metadata).To(Equal(tc.metadata))
				}
			}
		})
	}
}

func TestLegacyPoolWritesPreserveProvisioning(t *testing.T) {
	g := NewWithT(t)
	apiClient, err := client.New(testEnvironment.Config, client.Options{Scheme: testEnvironment.GetScheme()})
	g.Expect(err).NotTo(HaveOccurred())
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "legacy-pool-"}}
	g.Expect(apiClient.Create(testContext, namespace)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, namespace) })
	for _, kind := range []string{"OCIMachinePool", "OCIManagedMachinePool", "OCIVirtualMachinePool"} {
		for _, version := range []string{"v1beta1", "v1beta2"} {
			t.Run(kind+"/"+version, func(t *testing.T) {
				g := NewWithT(t)
				name := "preserve-" + version
				native := bridgeObject(kind, "v1beta3", namespace.Name, name)
				legacy := bridgeObject(kind, version, namespace.Name, name)
				key := client.ObjectKeyFromObject(native)
				g.Expect(apiClient.Create(testContext, native)).To(Succeed())

				// A legacy status replacement can omit or clear ready after the
				// pool was provisioned. Only current readiness should change.
				for _, replacement := range []map[string]interface{}{
					{"replicas": int64(2)},
					{"replicas": int64(2), "ready": false},
				} {
					native.Object["status"] = bridgeStatus(kind, true, "Provisioned")
					g.Expect(apiClient.Status().Update(testContext, native)).To(Succeed())
					g.Expect(apiClient.Get(testContext, key, legacy)).To(Succeed())
					g.Expect(legacy.Object["status"]).To(HaveKeyWithValue("ready", true))
					legacy.Object["status"] = replacement
					g.Expect(apiClient.Status().Update(testContext, legacy)).To(Succeed())
					g.Expect(apiClient.Get(testContext, key, native)).To(Succeed())
					expectBridgeMilestone(g, native, kind, true)
					g.Expect(native.Object["status"]).To(HaveKeyWithValue("ready", false))
					g.Expect(native.Object["status"]).To(HaveKeyWithValue("replicas", int64(2)))
				}
				g.Expect(native.GetDeletionTimestamp()).To(BeNil())

				g.Expect(apiClient.Patch(testContext, legacy, client.RawPatch(types.MergePatchType, []byte(`{"metadata":{"labels":{"test":"preserved"}}}`)))).To(Succeed())
				g.Expect(apiClient.Get(testContext, key, native)).To(Succeed())
				g.Expect(native.GetLabels()).To(HaveKeyWithValue("test", "preserved"))
				expectBridgeMilestone(g, native, kind, true)

				g.Expect(apiClient.Status().Patch(testContext, legacy, client.RawPatch(types.MergePatchType, []byte(`{"status":{"replicas":3}}`)))).To(Succeed())
				g.Expect(apiClient.Get(testContext, key, native)).To(Succeed())
				expectBridgeMilestone(g, native, kind, true)
				replicas, _, err := unstructured.NestedInt64(native.Object, "status", "replicas")
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(replicas).To(Equal(int64(3)))
				ready, _, err := unstructured.NestedBool(native.Object, "status", "ready")
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(ready).To(BeFalse())
			})
		}
	}
}

func bridgeObject(kind, version, namespace, name string) *unstructured.Unstructured {
	resource := &unstructured.Unstructured{Object: map[string]interface{}{"apiVersion": v3.GroupVersion.Group + "/" + version, "kind": kind, "metadata": map[string]interface{}{"name": name, "namespace": namespace, "annotations": map[string]interface{}{clusterv1.PausedAnnotation: ""}}}}
	spec := map[string]interface{}{}
	baseKind := strings.TrimSuffix(kind, "Template")
	if baseKind == "OCICluster" || baseKind == "OCIManagedCluster" {
		spec["compartmentId"] = "ocid1.compartment.oc1..conversion-test"
	}
	if baseKind == "OCIMachine" {
		spec["shape"] = "VM.Standard.E4.Flex"
		spec["metadata"] = map[string]interface{}{"provider-boot": "retained"}
	}
	if baseKind == "OCIManagedControlPlane" || baseKind == "OCIManagedMachinePool" {
		spec["version"] = "v1.34.0"
	}
	if strings.HasSuffix(kind, "Template") {
		spec = map[string]interface{}{"template": map[string]interface{}{"metadata": map[string]interface{}{"labels": map[string]interface{}{"team": "platform"}}, "spec": spec}}
	}
	resource.Object["spec"] = spec
	return resource
}

func bridgeStatus(kind string, milestone bool, reason string) map[string]interface{} {
	field := "provisioned"
	if kind == "OCIManagedControlPlane" {
		field = "controlPlaneInitialized"
	}
	status := map[string]interface{}{"ready": false, "initialization": map[string]interface{}{field: milestone}, "conditions": []interface{}{map[string]interface{}{"type": "Ready", "status": "False", "reason": reason, "message": "Current observation", "lastTransitionTime": "2026-11-16T00:00:00Z"}}}
	switch kind {
	case "OCIMachinePool", "OCIManagedMachinePool", "OCIVirtualMachinePool":
		status["ready"] = milestone
	default:
		delete(status, "ready")
	}
	if kind == "OCICluster" || kind == "OCIManagedCluster" {
		status["failureDomains"] = []interface{}{map[string]interface{}{"name": "ad-1", "controlPlane": true, "attributes": map[string]interface{}{"placement": "retained"}}}
	}
	if kind == "OCIManagedControlPlane" {
		status["addonStatus"] = map[string]interface{}{"cni": map[string]interface{}{"currentlyInstalledVersion": reason}}
	}
	return status
}

func expectBridgeMilestone(g Gomega, object *unstructured.Unstructured, kind string, want bool) {
	field := "provisioned"
	if kind == "OCIManagedControlPlane" {
		field = "controlPlaneInitialized"
	}
	actual, found, err := unstructured.NestedBool(object.Object, "status", "initialization", field)
	g.Expect(err).NotTo(HaveOccurred())
	if want {
		g.Expect(found).To(BeTrue())
		g.Expect(actual).To(BeTrue())
	} else {
		g.Expect(actual).To(BeFalse())
	}
}
