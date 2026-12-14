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
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	. "github.com/onsi/gomega"
	next "github.com/oracle/cluster-api-provider-oci/api/v1beta3"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apiextensionsclient "k8s.io/apiextensions-apiserver/pkg/client/clientset/clientset"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/discovery"
	"k8s.io/utils/ptr"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	utilconversion "sigs.k8s.io/cluster-api/util/conversion"
	"sigs.k8s.io/controller-runtime/pkg/client"
	controllerenvtest "sigs.k8s.io/controller-runtime/pkg/envtest"
)

func TestV1Beta3ServedAndStorageVersion(t *testing.T) {
	g := NewWithT(t)
	g.Expect(testEnvironment.GetScheme().IsVersionRegistered(next.GroupVersion)).To(BeTrue())
	extensions, err := apiextensionsclient.NewForConfig(testEnvironment.Config)
	g.Expect(err).NotTo(HaveOccurred())
	names := []string{"ociclusters", "ocimanagedclusters", "ocimachines", "ocimanagedcontrolplanes", "ociclustertemplates", "ocimachinetemplates", "ocimanagedclustertemplates", "ocimanagedcontrolplanetemplates", "ocimachinepools", "ocimanagedmachinepools", "ocivirtualmachinepools", "ocimachinepoolmachines", "ocimanagedmachinepooltemplates"}
	for _, name := range names {
		crd, err := extensions.ApiextensionsV1().CustomResourceDefinitions().Get(testContext, name+"."+next.GroupVersion.Group, metav1.GetOptions{})
		g.Expect(err).NotTo(HaveOccurred())
		g.Expect(crd.Spec.Versions).To(HaveLen(3))
		g.Expect(crd.Labels["cluster.x-k8s.io/v1beta1"]).To(Equal("v1beta1_v1beta2"))
		g.Expect(crd.Labels["cluster.x-k8s.io/v1beta2"]).To(BeEmpty())
		g.Expect(crd.Status.StoredVersions).To(Equal([]string{"v1beta3"}))
		for _, version := range crd.Spec.Versions {
			switch version.Name {
			case "v1beta1", "v1beta2":
				g.Expect(version.Served).To(BeTrue())
				g.Expect(version.Storage).To(BeFalse())
			case "v1beta3":
				g.Expect(version.Served).To(BeTrue())
				g.Expect(version.Storage).To(BeTrue())
			default:
				t.Fatalf("unexpected version %s", version.Name)
			}
		}
	}
	identity, err := extensions.ApiextensionsV1().CustomResourceDefinitions().Get(testContext, "ociclusteridentities."+next.GroupVersion.Group, metav1.GetOptions{})
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(identity.Spec.Versions).To(HaveLen(2))
	g.Expect(identity.Status.StoredVersions).To(Equal([]string{"v1beta2"}))
	d, err := discovery.NewDiscoveryClientForConfig(testEnvironment.Config)
	g.Expect(err).NotTo(HaveOccurred())
	resources, err := d.ServerResourcesForGroupVersion(next.GroupVersion.String())
	g.Expect(err).NotTo(HaveOccurred())
	var discovered []string
	for _, r := range resources.APIResources {
		if !strings.Contains(r.Name, "/") {
			discovered = append(discovered, r.Name)
		}
	}
	g.Expect(discovered).To(ConsistOf(names))
}

func TestLegacyControlPlaneTemplateReadWithLargeAnnotations(t *testing.T) {
	g := NewWithT(t)
	root, err := filepath.Abs(filepath.Join("..", ".."))
	g.Expect(err).NotTo(HaveOccurred())
	definitions, err := renderedCAPOCICRDs(root)
	g.Expect(err).NotTo(HaveOccurred())
	const kind = "OCIManagedControlPlaneTemplate"
	var templateCRD *apiextensionsv1.CustomResourceDefinition
	for _, definition := range definitions {
		if definition.Spec.Names.Kind == kind {
			templateCRD = definition
			break
		}
	}
	g.Expect(templateCRD).NotTo(BeNil())
	g.Expect(templateCRD.Spec.Conversion).To(BeNil())

	// Use the rendered legacy strategy without the test harness's automatic webhook.
	scheme := runtime.NewScheme()
	g.Expect(corev1.AddToScheme(scheme)).To(Succeed())
	isolated := &controllerenvtest.Environment{
		Scheme:            scheme,
		CRDInstallOptions: controllerenvtest.CRDInstallOptions{CRDs: []*apiextensionsv1.CustomResourceDefinition{templateCRD}},
	}
	config, err := isolated.Start()
	g.Expect(err).NotTo(HaveOccurred())
	t.Cleanup(func() { g.Expect(isolated.Stop()).To(Succeed()) })
	c, err := client.New(config, client.Options{Scheme: scheme})
	g.Expect(err).NotTo(HaveOccurred())
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "large-template-"}}
	g.Expect(c.Create(testContext, namespace)).To(Succeed())

	template := bridgeObject(kind, "v1beta2", namespace.Name, "existing-template")
	addons := []interface{}{map[string]interface{}{
		"name": "example", "configurations": []interface{}{map[string]interface{}{"key": "config", "value": strings.Repeat("x", 140000)}},
	}}
	g.Expect(unstructured.SetNestedSlice(template.Object, addons, "spec", "template", "spec", "addons")).To(Succeed())
	applied, err := json.Marshal(template.Object)
	g.Expect(err).NotTo(HaveOccurred())
	const appliedAnnotation = "kubectl.kubernetes.io/last-applied-configuration"
	template.SetAnnotations(map[string]string{appliedAnnotation: string(applied)})
	g.Expect(c.Create(testContext, template)).To(Succeed())

	legacy := bridgeObject(kind, "v1beta1", namespace.Name, template.GetName())
	g.Expect(c.Get(testContext, client.ObjectKeyFromObject(template), legacy)).To(Succeed())
	g.Expect(legacy.GetUID()).To(Equal(template.GetUID()))
	g.Expect(legacy.GetAnnotations()).To(HaveKeyWithValue(appliedAnnotation, string(applied)))
	g.Expect(legacy.GetAnnotations()).NotTo(HaveKey(utilconversion.DataAnnotation))
}

func TestNativeControlPlanePreservesLegacyVersion(t *testing.T) {
	g := NewWithT(t)
	c, err := client.New(testEnvironment.Config, client.Options{Scheme: integrationScheme()})
	g.Expect(err).NotTo(HaveOccurred())
	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "oke-legacy-version-"}}
	g.Expect(c.Create(testContext, ns)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, ns) })
	for _, version := range []string{"v1beta1", "v1beta2"} {
		for _, tc := range []struct {
			name  string
			value *string
		}{
			{"missing", nil},
			{"empty", ptr.To("")},
			{"unprefixed", ptr.To("1.34.1")},
			{"invalid", ptr.To("not-a-version")},
			{"long", ptr.To(strings.Repeat("1", 257))},
		} {
			t.Run(version+"/"+tc.name, func(t *testing.T) {
				g := NewWithT(t)
				old := bridgeObject("OCIManagedControlPlane", version, ns.Name, tc.name+"-"+version)
				if tc.value == nil {
					unstructured.RemoveNestedField(old.Object, "spec", "version")
				} else {
					g.Expect(unstructured.SetNestedField(old.Object, *tc.value, "spec", "version")).To(Succeed())
				}
				g.Expect(c.Create(testContext, old)).To(Succeed())
				key := client.ObjectKeyFromObject(old)
				native := &next.OCIManagedControlPlane{}
				g.Expect(c.Get(testContext, key, native)).To(Succeed())
				g.Expect(native.Spec.Version).To(Equal(tc.value))

				// clusterctl move recreates the object through the storage API.
				recreated := native.DeepCopy()
				recreated.ObjectMeta = metav1.ObjectMeta{Name: native.Name + "-moved", Namespace: ns.Name, Annotations: native.Annotations}
				g.Expect(c.Create(testContext, recreated)).To(Succeed())
				g.Expect(recreated.Spec.Version).To(Equal(tc.value))

				native.Status.Initialization.ControlPlaneInitialized = ptr.To(true)
				g.Expect(c.Status().Update(testContext, native)).To(Succeed())
				g.Expect(c.Get(testContext, key, native)).To(Succeed())
				g.Expect(native.Status.Initialization.ControlPlaneInitialized).To(Equal(ptr.To(true)))
				g.Expect(native.Spec.Version).To(Equal(tc.value))

				before := native.DeepCopy()
				native.Spec.ControlPlaneEndpoint.Host = "198.51.100.20"
				native.Spec.ControlPlaneEndpoint.Port = 6443
				g.Expect(c.Patch(testContext, native, client.MergeFrom(before))).To(Succeed())
				g.Expect(native.Spec.Version).To(Equal(tc.value))

				native.Spec.Version = ptr.To("another-invalid-version")
				g.Expect(c.Update(testContext, native)).To(Succeed())
				g.Expect(native.Spec.Version).To(Equal(ptr.To("another-invalid-version")))
				native.Spec.Version = ptr.To("v1.34.1")
				g.Expect(c.Update(testContext, native)).To(Succeed())
				native.Spec.Version = nil
				g.Expect(c.Update(testContext, native)).To(Succeed())
				g.Expect(native.Spec.Version).To(BeNil())
			})
		}
	}
}

func TestUnnamedLegacyFailureDomainDoesNotBlockNativeStatus(t *testing.T) {
	g := NewWithT(t)
	c, err := client.New(testEnvironment.Config, client.Options{Scheme: integrationScheme()})
	g.Expect(err).NotTo(HaveOccurred())
	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "unnamed-failure-domain-"}}
	g.Expect(c.Create(testContext, ns)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, ns) })

	for _, kind := range []string{"OCICluster", "OCIManagedCluster"} {
		for _, version := range []string{"v1beta1", "v1beta2"} {
			t.Run(kind+"/"+version, func(t *testing.T) {
				g := NewWithT(t)
				name := strings.ToLower(kind) + "-" + version
				legacy := bridgeObject(kind, version, ns.Name, name)
				g.Expect(c.Create(testContext, legacy)).To(Succeed())
				legacy.Object["status"] = map[string]any{
					"failureDomains": map[string]any{
						"":  map[string]any{},
						"2": map[string]any{"attributes": map[string]any{"AvailabilityDomain": "ad-2"}},
					},
				}
				g.Expect(c.Status().Update(testContext, legacy)).To(Succeed())

				stored := bridgeObject(kind, "v1beta3", ns.Name, name)
				key := client.ObjectKeyFromObject(legacy)
				g.Expect(c.Get(testContext, key, stored)).To(Succeed())
				domains, _, err := unstructured.NestedSlice(stored.Object, "status", "failureDomains")
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(domains).To(ConsistOf(And(
					HaveKeyWithValue("name", "2"),
					HaveKeyWithValue("attributes", map[string]any{"AvailabilityDomain": "ad-2"}),
				)))

				before := stored.DeepCopy()
				g.Expect(unstructured.SetNestedField(stored.Object, true, "status", "initialization", "provisioned")).To(Succeed())
				g.Expect(c.Status().Patch(testContext, stored, client.MergeFrom(before))).To(Succeed())
				g.Expect(c.Get(testContext, key, legacy)).To(Succeed())
				ready, _, err := unstructured.NestedBool(legacy.Object, "status", "ready")
				g.Expect(err).NotTo(HaveOccurred())
				g.Expect(ready).To(BeTrue())
			})
		}
	}
}

func TestV1Beta3SchemaValidationInIsolatedAPIServer(t *testing.T) {
	g := NewWithT(t)
	extensions, err := apiextensionsclient.NewForConfig(testEnvironment.Config)
	g.Expect(err).NotTo(HaveOccurred())
	var crds []*apiextensionsv1.CustomResourceDefinition
	for _, name := range []string{"ociclusters", "ocimanagedcontrolplanetemplates"} {
		original, err := extensions.ApiextensionsV1().CustomResourceDefinitions().Get(testContext, name+"."+next.GroupVersion.Group, metav1.GetOptions{})
		g.Expect(err).NotTo(HaveOccurred())
		copy := original.DeepCopy()
		copy.ObjectMeta = metav1.ObjectMeta{Name: original.Name}
		copy.Status = apiextensionsv1.CustomResourceDefinitionStatus{}
		for _, version := range copy.Spec.Versions {
			if version.Name == "v1beta3" {
				copy.Spec.Versions = []apiextensionsv1.CustomResourceDefinitionVersion{version}
				break
			}
		}
		copy.Spec.Conversion = &apiextensionsv1.CustomResourceConversion{Strategy: apiextensionsv1.NoneConverter}
		crds = append(crds, copy)
	}
	// These single-version copies isolate schema validation from conversion/admission.
	scheme := runtime.NewScheme()
	g.Expect(corev1.AddToScheme(scheme)).To(Succeed())
	g.Expect(next.AddToScheme(scheme)).To(Succeed())
	isolated := &controllerenvtest.Environment{Scheme: scheme, CRDInstallOptions: controllerenvtest.CRDInstallOptions{CRDs: crds}}
	config, err := isolated.Start()
	g.Expect(err).NotTo(HaveOccurred())
	t.Cleanup(func() { g.Expect(isolated.Stop()).To(Succeed()) })
	c, err := client.New(config, client.Options{Scheme: scheme})
	g.Expect(err).NotTo(HaveOccurred())
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "v3-validation"}}
	g.Expect(c.Create(testContext, namespace)).To(Succeed())
	for _, version := range []*string{nil, ptr.To("")} {
		template := &next.OCIManagedControlPlaneTemplate{
			ObjectMeta: metav1.ObjectMeta{GenerateName: "template-", Namespace: namespace.Name},
		}
		template.Spec.Template.ObjectMeta.Labels = map[string]string{"intent": "kept"}
		template.Spec.Template.Spec.Version = version
		g.Expect(c.Create(testContext, template)).To(Succeed())
	}
	cluster := &next.OCICluster{ObjectMeta: metav1.ObjectMeta{Name: "cluster", Namespace: namespace.Name}, Spec: next.OCIClusterSpec{CompartmentId: "compartment"}, Status: next.OCIClusterStatus{Initialization: next.OCIClusterInitializationStatus{Provisioned: ptr.To(true)}}}
	g.Expect(c.Create(testContext, cluster)).To(Succeed())
	g.Expect(cluster.Status.Initialization.Provisioned).To(BeNil(), "Create must discard status")
	cluster.Status = next.OCIClusterStatus{Initialization: next.OCIClusterInitializationStatus{Provisioned: ptr.To(true)}, FailureDomains: []clusterv1.FailureDomain{{Name: "ad", Attributes: map[string]string{"oci-ad": "AD-1"}}}, Conditions: []metav1.Condition{{Type: "Ready", Status: metav1.ConditionTrue, Reason: "Ready", ObservedGeneration: cluster.Generation, LastTransitionTime: metav1.NewTime(time.Now())}}}
	g.Expect(c.Status().Update(testContext, cluster)).To(Succeed())
	stored := &next.OCICluster{}
	g.Expect(c.Get(testContext, client.ObjectKeyFromObject(cluster), stored)).To(Succeed())
	g.Expect(stored.Status.Initialization.Provisioned).To(Equal(ptr.To(true)))
	g.Expect(stored.Status.Conditions).To(HaveLen(1))
	stored.Status.FailureDomains = append(stored.Status.FailureDomains, stored.Status.FailureDomains[0])
	g.Expect(apierrors.IsInvalid(c.Status().Update(testContext, stored))).To(BeTrue(), "duplicate named failure domains were accepted")
}
