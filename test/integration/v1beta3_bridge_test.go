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
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	utilconversion "sigs.k8s.io/cluster-api/util/conversion"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	crconversion "sigs.k8s.io/controller-runtime/pkg/webhook/conversion"
)

// Exercise v3 status and template round trips in isolation with v2 storage.
// The released CRDs keep v3 unserved.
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
				g.Expect(version.Served).To(BeFalse(), crd.Name)
				g.Expect(version.Storage).To(BeFalse(), crd.Name)
				version.Served = true
				kinds = append(kinds, crd.Spec.Names.Kind)
			}
		}
		g.Expect(storage).To(Equal([]string{"v1beta2"}), crd.Name)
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
			g.Expect(apiClient.Create(testContext, source)).To(Succeed())
			key := client.ObjectKeyFromObject(source)
			uid := source.GetUID()
			current := bridgeObject(kind, "v1beta3", namespace.Name, name)
			g.Expect(apiClient.Get(testContext, key, current)).To(Succeed())
			if strings.HasSuffix(kind, "Template") {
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
				expectBridgeMilestone(g, current, kind, false)
				for _, version := range []string{"v1beta1", "v1beta2"} {
					view := bridgeObject(kind, version, namespace.Name, name)
					g.Expect(apiClient.Get(testContext, key, view)).To(Succeed())
					fake := bridgeObject(kind, "v1beta3", namespace.Name, name)
					fake.Object["status"] = bridgeStatus(kind, true, "Forged")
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
				// /status discards this metadata write. Initialization and addon state must
				// therefore survive in typed v2 status rather than the stale snapshot.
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
					forged := bridgeObject(kind, "v1beta3", namespace.Name, name)
					forged.Object["status"] = bridgeStatus(kind, false, "Forged")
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
					// Typed old /status updates retain history even while Ready remains false.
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
					// Create through each old API also strips supplied status and ignores
					// the snapshot's status when rendering the new view.
					draft := bridgeObject(kind, version, namespace.Name, name+"-"+version)
					draft.Object["status"] = map[string]interface{}{"ready": true, "initialized": true, "v1beta2": map[string]interface{}{"initialization": map[string]interface{}{"provisioned": true, "controlPlaneInitialized": true}}}
					forged.Object["status"] = bridgeStatus(kind, true, "Forged")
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

			legacy := bridgeObject(controlPlane.GetKind(), "v1beta1", namespace.Name, controlPlane.GetName())
			g.Expect(c.Get(testContext, key, legacy)).To(Succeed())
			if tc.preBridgeWriter {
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
				unstructured.RemoveNestedField(legacy.Object, "status", "v1beta2", "addonStatus")
				if tc.typedStatus != nil {
					g.Expect(unstructured.SetNestedMap(legacy.Object, tc.typedStatus, "status", "v1beta2", "addonStatus")).To(Succeed())
				}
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
	if kind == "OCICluster" || kind == "OCIManagedCluster" {
		status["failureDomains"] = []interface{}{map[string]interface{}{"name": "ad-1", "controlPlane": true, "attributes": map[string]interface{}{"placement": "retained"}}}
	}
	if kind == "OCIManagedControlPlane" {
		status["initialized"] = false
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
