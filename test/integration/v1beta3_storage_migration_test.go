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
	"fmt"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	. "github.com/onsi/gomega"
	v3 "github.com/oracle/cluster-api-provider-oci/api/v1beta3"
	"github.com/oracle/cluster-api-provider-oci/controllers"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/controllers/crdmigrator"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	controllerenvtest "sigs.k8s.io/controller-runtime/pkg/envtest"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
)

func TestV1Beta3StorageMigration(t *testing.T) {
	g := NewWithT(t)
	// Use the running conversion webhook, but a separate API server so the test
	// exercises an actual v2-storage installation and upgrade without disturbing
	// the controller lifecycle tests.
	definitions := &apiextensionsv1.CustomResourceDefinitionList{}
	g.Expect(testEnvironment.GetAPIReader().List(testContext, definitions)).To(Succeed())
	var oldCRDs, newCRDs []*apiextensionsv1.CustomResourceDefinition
	for i := range definitions.Items {
		original := &definitions.Items[i]
		if original.Spec.Group != v3.GroupVersion.Group || original.Spec.Names.Kind == "OCIClusterIdentity" {
			continue
		}
		current := original.DeepCopy()
		current.ObjectMeta = metav1.ObjectMeta{Name: original.Name}
		current.Status = apiextensionsv1.CustomResourceDefinitionStatus{}
		newCRDs = append(newCRDs, current)
		previous := current.DeepCopy()
		previous.Spec.Versions = nil
		for _, version := range current.Spec.Versions {
			if version.Name == "v1beta3" {
				continue
			}
			version.Storage = version.Name == "v1beta2"
			previous.Spec.Versions = append(previous.Spec.Versions, version)
		}
		oldCRDs = append(oldCRDs, previous)
	}
	g.Expect(newCRDs).To(HaveLen(13))
	sort.Slice(newCRDs, func(i, j int) bool { return newCRDs[i].Name < newCRDs[j].Name })
	isolated := &controllerenvtest.Environment{Scheme: testEnvironment.GetScheme()}
	config, err := isolated.Start()
	g.Expect(err).NotTo(HaveOccurred())
	t.Cleanup(func() { g.Expect(isolated.Stop()).To(Succeed()) })
	// Install explicitly so envtest retains the running webhook's URL and CA
	// instead of replacing them with this API server's unused webhook endpoint.
	_, err = controllerenvtest.InstallCRDs(config, controllerenvtest.CRDInstallOptions{
		Scheme: testEnvironment.GetScheme(), CRDs: oldCRDs,
	})
	g.Expect(err).NotTo(HaveOccurred())
	c, err := client.New(config, client.Options{Scheme: testEnvironment.GetScheme()})
	g.Expect(err).NotTo(HaveOccurred())
	namespaces := []string{"storage-watched", "storage-outside-watch"}
	for _, namespace := range namespaces {
		g.Expect(c.Create(testContext, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace}})).To(Succeed())
	}
	type fixture struct {
		kind            string
		key             client.ObjectKey
		uid             types.UID
		resourceVersion string
		generation      int64
	}
	var fixtures []fixture
	for i, crd := range newCRDs {
		for _, namespace := range namespaces {
			kind := crd.Spec.Names.Kind
			object := bridgeObject(kind, "v1beta2", namespace, fmt.Sprintf("stored-%d", i))
			if kind == "OCIManagedControlPlane" {
				if namespace == namespaces[0] {
					unstructured.RemoveNestedField(object.Object, "spec", "version")
				} else {
					g.Expect(unstructured.SetNestedField(object.Object, "1.34.1", "spec", "version")).To(Succeed())
				}
			}
			g.Expect(c.Create(testContext, object)).To(Succeed())
			if !strings.HasSuffix(kind, "Template") {
				// Historical Ready records must establish initialization even
				// without the new typed initialization mirror or a snapshot.
				object.Object["status"] = map[string]interface{}{"ready": true}
				if kind == "OCIManagedControlPlane" {
					object.Object["status"].(map[string]interface{})["initialized"] = true
				}
				g.Expect(c.Status().Update(testContext, object)).To(Succeed())
			}
			fixtures = append(fixtures, fixture{kind, client.ObjectKeyFromObject(object), object.GetUID(), object.GetResourceVersion(), object.GetGeneration()})
		}
	}
	// Old managed-field API versions are consulted during migration too. These
	// objects fit the annotation limit until redundant spec/status snapshots are
	// added, so cover both retained APIs before changing the storage version.
	for _, version := range []string{"v1beta1", "v1beta2"} {
		object := bridgeObject("OCIMachine", version, namespaces[1], "large-"+version)
		object.SetAnnotations(map[string]string{clusterv1.PausedAnnotation: "", "example.com/note": strings.Repeat("n", 260000)})
		g.Expect(unstructured.SetNestedStringMap(object.Object, map[string]string{"startup-data": strings.Repeat("x", 4096)}, "spec", "metadata")).To(Succeed())
		g.Expect(c.Create(testContext, object)).To(Succeed())
		object.Object["status"] = map[string]interface{}{"ready": true}
		g.Expect(c.Status().Update(testContext, object)).To(Succeed())
		fixtures = append(fixtures, fixture{"OCIMachine", client.ObjectKeyFromObject(object), object.GetUID(), object.GetResourceVersion(), object.GetGeneration()})
	}
	for _, definition := range newCRDs {
		stored := &apiextensionsv1.CustomResourceDefinition{}
		g.Expect(c.Get(testContext, client.ObjectKey{Name: definition.Name}, stored)).To(Succeed())
		g.Expect(stored.Status.StoredVersions).To(Equal([]string{"v1beta2"}))
		stored.Spec.Versions = definition.Spec.Versions
		g.Expect(c.Update(testContext, stored)).To(Succeed())
	}

	mgr, err := ctrl.NewManager(config, ctrl.Options{
		Scheme:  testEnvironment.GetScheme(),
		Metrics: metricsserver.Options{BindAddress: "0"},
		Cache:   cache.Options{DefaultNamespaces: map[string]cache.Config{namespaces[0]: {}}},
	})
	g.Expect(err).NotTo(HaveOccurred())
	ctx, cancel := context.WithCancel(testContext)
	t.Cleanup(cancel)
	g.Expect((&crdmigrator.CRDMigrator{
		Client:    mgr.GetClient(),
		APIReader: mgr.GetAPIReader(),
		// The production configuration must migrate outside the watch namespace
		// and must not require disabled pool controllers' informers.
		Config: controllers.CRDMigratorConfig(false, false),
	}).SetupWithManager(ctx, mgr, controller.Options{MaxConcurrentReconciles: 1, SkipNameValidation: ptr.To(true)})).To(Succeed())
	done := make(chan error, 1)
	go func() { done <- mgr.Start(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			g.Expect(err).NotTo(HaveOccurred())
		case <-time.After(15 * time.Second):
			t.Error("storage migration manager did not stop")
		}
	})
	for _, definition := range newCRDs {
		g.Eventually(func(g Gomega) {
			stored := &apiextensionsv1.CustomResourceDefinition{}
			g.Expect(c.Get(testContext, client.ObjectKey{Name: definition.Name}, stored)).To(Succeed())
			g.Expect(stored.Status.StoredVersions).To(Equal([]string{"v1beta3"}))
			g.Expect(stored.Annotations[clusterv1.CRDMigrationObservedGenerationAnnotation]).To(Equal(strconv.FormatInt(stored.Generation, 10)))
		}).WithTimeout(30 * time.Second).WithPolling(100 * time.Millisecond).Should(Succeed())
	}
	for _, fixture := range fixtures {
		current := bridgeObject(fixture.kind, "v1beta3", fixture.key.Namespace, fixture.key.Name)
		g.Expect(c.Get(testContext, fixture.key, current)).To(Succeed())
		g.Expect(current.GetResourceVersion()).NotTo(Equal(fixture.resourceVersion), "migration did not rewrite %s %s", fixture.kind, fixture.key)
		g.Expect(current.GetUID()).To(Equal(fixture.uid))
		g.Expect(current.GetGeneration()).To(Equal(fixture.generation))
		if !strings.HasSuffix(fixture.kind, "Template") {
			expectBridgeMilestone(g, current, fixture.kind, true)
		}
		for _, version := range []string{"v1beta1", "v1beta2"} {
			legacy := bridgeObject(fixture.kind, version, fixture.key.Namespace, fixture.key.Name)
			g.Expect(c.Get(testContext, fixture.key, legacy)).To(Succeed())
			annotations := legacy.GetAnnotations()
			annotations["example.com/old-client"] = version
			legacy.SetAnnotations(annotations)
			g.Expect(c.Update(testContext, legacy)).To(Succeed())
			if !strings.HasSuffix(fixture.kind, "Template") {
				g.Expect(c.Get(testContext, fixture.key, legacy)).To(Succeed())
				// Use the same status patch as legacy condition writers. Keep the
				// projected provisioning flag supplied by the conversion webhook.
				g.Expect(c.Status().Patch(testContext, legacy, client.RawPatch(types.MergePatchType, []byte(`{"status":{"conditions":[{"type":"Ready","status":"True","lastTransitionTime":"2026-11-16T00:00:00Z"}]}}`)))).To(Succeed())
				g.Expect(c.Get(testContext, fixture.key, current)).To(Succeed())
				expectBridgeMilestone(g, current, fixture.kind, true)
			}
		}
	}
}
