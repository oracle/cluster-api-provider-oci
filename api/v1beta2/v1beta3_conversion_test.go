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

package v1beta2_test

import (
	"bytes"
	"encoding/json"
	"maps"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	legacyapi "github.com/oracle/cluster-api-provider-oci/api/v1beta1"
	old "github.com/oracle/cluster-api-provider-oci/api/v1beta2"
	next "github.com/oracle/cluster-api-provider-oci/api/v1beta3"
	oldexp "github.com/oracle/cluster-api-provider-oci/exp/api/v1beta2"
	nextexp "github.com/oracle/cluster-api-provider-oci/exp/api/v1beta3"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	utilconversion "sigs.k8s.io/cluster-api/util/conversion"
	"sigs.k8s.io/randfill"
)

type conversionFixture struct {
	name string
	old  func() runtime.Object
	next func() runtime.Object
}

func conversionFixtures() []conversionFixture {
	return []conversionFixture{
		{"OCICluster", func() runtime.Object { return &old.OCICluster{} }, func() runtime.Object { return &next.OCICluster{} }},
		{"OCIManagedCluster", func() runtime.Object { return &old.OCIManagedCluster{} }, func() runtime.Object { return &next.OCIManagedCluster{} }},
		{"OCIMachine", func() runtime.Object { return &old.OCIMachine{} }, func() runtime.Object { return &next.OCIMachine{} }},
		{"OCIManagedControlPlane", func() runtime.Object { return &old.OCIManagedControlPlane{} }, func() runtime.Object { return &next.OCIManagedControlPlane{} }},
		{"OCIClusterTemplate", func() runtime.Object { return &old.OCIClusterTemplate{} }, func() runtime.Object { return &next.OCIClusterTemplate{} }},
		{"OCIMachineTemplate", func() runtime.Object { return &old.OCIMachineTemplate{} }, func() runtime.Object { return &next.OCIMachineTemplate{} }},
		{"OCIManagedClusterTemplate", func() runtime.Object { return &old.OCIManagedClusterTemplate{} }, func() runtime.Object { return &next.OCIManagedClusterTemplate{} }},
		{"OCIManagedControlPlaneTemplate", func() runtime.Object { return &old.OCIManagedControlPlaneTemplate{} }, func() runtime.Object { return &next.OCIManagedControlPlaneTemplate{} }},
		{"OCIMachinePool", func() runtime.Object { return &oldexp.OCIMachinePool{} }, func() runtime.Object { return &nextexp.OCIMachinePool{} }},
		{"OCIManagedMachinePool", func() runtime.Object { return &oldexp.OCIManagedMachinePool{} }, func() runtime.Object { return &nextexp.OCIManagedMachinePool{} }},
		{"OCIVirtualMachinePool", func() runtime.Object { return &oldexp.OCIVirtualMachinePool{} }, func() runtime.Object { return &nextexp.OCIVirtualMachinePool{} }},
		{"OCIMachinePoolMachine", func() runtime.Object { return &oldexp.OCIMachinePoolMachine{} }, func() runtime.Object { return &nextexp.OCIMachinePoolMachine{} }},
		{"OCIManagedMachinePoolTemplate", func() runtime.Object { return &oldexp.OCIManagedMachinePoolTemplate{} }, func() runtime.Object { return &nextexp.OCIManagedMachinePoolTemplate{} }},
	}
}

func conversionScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{legacyapi.AddToScheme, old.AddToScheme, oldexp.AddToScheme, next.AddToScheme, nextexp.AddToScheme} {
		if err := add(scheme); err != nil {
			t.Fatal(err)
		}
	}
	return scheme
}

func canonicalObjectJSON(t *testing.T, object runtime.Object) []byte {
	t.Helper()
	copy := object.DeepCopyObject()
	copy.GetObjectKind().SetGroupVersionKind(schema.GroupVersionKind{})
	metadata := copy.(metav1.Object)
	annotations := metadata.GetAnnotations()
	delete(annotations, utilconversion.DataAnnotation)
	metadata.SetAnnotations(annotations)
	// Standard snapshots omit empty maps; an empty template metadata object has
	// the same API meaning as omitted metadata. Keep all nonempty values intact.
	spec := reflect.ValueOf(copy).Elem().FieldByName("Spec")
	if template := spec.FieldByName("Template"); template.IsValid() {
		if metadata := template.FieldByName("ObjectMeta"); metadata.IsValid() {
			for _, name := range []string{"Labels", "Annotations"} {
				field := metadata.FieldByName(name)
				if field.Len() == 0 {
					field.SetZero()
				}
			}
		}
	}
	// FailureDomains is a list-map: only entry order is normalized, never provider fields.
	value := reflect.ValueOf(copy).Elem().FieldByName("Status")
	if value.IsValid() {
		domains := value.FieldByName("FailureDomains")
		if domains.IsValid() && domains.Kind() == reflect.Slice {
			sort.Slice(domains.Interface(), func(i, j int) bool {
				return domains.Index(i).FieldByName("Name").String() < domains.Index(j).FieldByName("Name").String()
			})
		}
	}
	raw, err := json.Marshal(copy)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestV1Beta3TypedRoundTrips(t *testing.T) {
	scheme := conversionScheme(t)
	fill := randfill.New().NilChance(0.3).NumElements(0, 3).Funcs(
		func(value *clusterv1beta1.FailureDomains, c randfill.Continue) {
			c.FillNoCustom(value)
			if domain, exists := (*value)[""]; exists {
				name := "domain"
				for {
					if _, exists := (*value)[name]; !exists {
						break
					}
					name += "x"
				}
				delete(*value, "")
				(*value)[name] = domain
			}
		},
		func(value *metav1.ObjectMeta, c randfill.Continue) {
			*value = metav1.ObjectMeta{Name: "resource", Namespace: "default", UID: "same-resource-uid", Generation: 7, Labels: map[string]string{"retained": "label"}, Annotations: map[string]string{"retained": "annotation"}}
		},
		func(value *metav1.Time, c randfill.Continue) {
			*value = metav1.NewTime(time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC))
		},
		func(value *apiextensionsv1.JSON, c randfill.Continue) {
			value.Raw = []byte(`{"integer":9007199254740993,"nested":[true,null,{"a":"b"}]}`)
		},
		func(value *runtime.RawExtension, c randfill.Continue) {
			value.Raw = []byte(`{"nested":{"value":true}}`)
		},
		func(value *[]clusterv1.FailureDomain, c randfill.Continue) {
			c.FillNoCustom(value)
			seen := map[string]bool{}
			for i := range *value {
				domain := &(*value)[i]
				if domain.Name == "" {
					domain.Name = "domain"
				}
				for seen[domain.Name] {
					domain.Name += "x"
				}
				seen[domain.Name] = true
			}
		},
	)
	for _, fixture := range conversionFixtures() {
		t.Run(fixture.name, func(t *testing.T) {
			for _, direction := range []bool{false, true} {
				for iteration := 0; iteration < 25; iteration++ {
					source, intermediate, restored := fixture.old(), fixture.next(), fixture.old()
					if direction {
						source, intermediate, restored = fixture.next(), fixture.old(), fixture.next()
					}
					fill.Fill(source)
					// Current bridge objects explicitly represent initialization; bootstrap
					// objects without a bridge are covered by focused tests below.
					if !direction {
						status := reflect.ValueOf(source).Elem().FieldByName("Status")
						if status.IsValid() {
							bridge := status.FieldByName("V1Beta2")
							if bridge.IsNil() {
								bridge.Set(reflect.New(bridge.Type().Elem()))
							}
							initialization := bridge.Elem().FieldByName("Initialization")
							if initialization.IsNil() {
								initialization.Set(reflect.New(initialization.Type().Elem()))
							}
						}
					}
					source.GetObjectKind().SetGroupVersionKind(schema.GroupVersionKind{})
					expected := canonicalObjectJSON(t, source)
					if err := scheme.Convert(source, intermediate, nil); err != nil {
						t.Fatalf("iteration %d new-source=%v: %v", iteration, direction, err)
					}
					if err := scheme.Convert(intermediate, restored, nil); err != nil {
						t.Fatalf("iteration %d restore new-source=%v: %v", iteration, direction, err)
					}
					actual := canonicalObjectJSON(t, restored)
					if !bytes.Equal(expected, actual) {
						t.Fatalf("iteration %d new-source=%v changed fields:\nwant %s\n got %s", iteration, direction, expected, actual)
					}
					if actualSource := canonicalObjectJSON(t, source); !bytes.Equal(expected, actualSource) {
						t.Fatal("conversion mutated its source")
					}
				}
			}
		})
	}
}

func TestLegacySchemesKeepV1Beta3Inactive(t *testing.T) {
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{legacyapi.AddToScheme, old.AddToScheme, oldexp.AddToScheme} {
		if err := add(scheme); err != nil {
			t.Fatal(err)
		}
	}
	for gvk := range scheme.AllKnownTypes() {
		if gvk.Group == next.GroupVersion.Group && gvk.Version == "v1beta3" {
			t.Fatalf("legacy scheme activated %s", gvk)
		}
	}
	if _, ok := any(&old.OCICluster{}).(interface{ Hub() }); ok {
		t.Fatal("v2 remained a second hub")
	}
	if _, ok := any(&next.OCICluster{}).(interface{ Hub() }); !ok {
		t.Fatal("v3 conversion hub is missing")
	}
}

func TestInitializationSurvivesLegacyStatusChanges(t *testing.T) {
	scheme := conversionScheme(t)
	for _, fixture := range conversionFixtures() {
		if _, exists := reflect.TypeOf(fixture.next()).Elem().FieldByName("Status"); !exists {
			continue
		}
		t.Run(fixture.name, func(t *testing.T) {
			source, legacy, restored := fixture.next(), fixture.old(), fixture.next()
			source.(metav1.Object).SetUID("resource-uid")
			status := reflect.ValueOf(source).Elem().FieldByName("Status")
			initialization := status.FieldByName("Initialization").Field(0)
			completed := true
			initialization.Set(reflect.ValueOf(&completed))
			if err := scheme.Convert(source, legacy, nil); err != nil {
				t.Fatal(err)
			}
			legacyStatus := reflect.ValueOf(legacy).Elem().FieldByName("Status")
			legacyStatus.FieldByName("Ready").SetBool(false)
			if field := legacyStatus.FieldByName("Initialized"); field.IsValid() {
				field.SetBool(false)
			}
			if err := scheme.Convert(legacy, restored, nil); err != nil {
				t.Fatal(err)
			}
			value := reflect.ValueOf(restored).Elem().FieldByName("Status").FieldByName("Initialization").Field(0)
			if value.IsNil() || !value.Elem().Bool() {
				t.Fatal("legacy false erased completed initialization")
			}
			incomplete := false
			initialization.Set(reflect.ValueOf(&incomplete))
			if err := scheme.Convert(source, legacy, nil); err != nil {
				t.Fatal(err)
			}
			legacyStatus.FieldByName("Ready").SetBool(true)
			if field := legacyStatus.FieldByName("Initialized"); field.IsValid() {
				field.SetBool(true)
			}
			// Pre-bridge objects seed completed initialization from legacy readiness.
			legacyStatus.FieldByName("V1Beta2").SetZero()
			if err := scheme.Convert(legacy, restored, nil); err != nil {
				t.Fatal(err)
			}
			value = reflect.ValueOf(restored).Elem().FieldByName("Status").FieldByName("Initialization").Field(0)
			if value.IsNil() || !value.Elem().Bool() {
				t.Fatal("legacy completion did not establish initialization")
			}

		})
	}
}

func TestFailureDomainRepresentationAndLegacyEdits(t *testing.T) {
	scheme := conversionScheme(t)
	source := &next.OCICluster{ObjectMeta: metav1.ObjectMeta{UID: "cluster-uid"}, Status: next.OCIClusterStatus{FailureDomains: []clusterv1.FailureDomain{{Name: "z", ControlPlane: nil, Attributes: map[string]string{"oci-ad": "AD-1", "unknown": "kept"}}, {Name: "a", ControlPlane: new(bool)}}}}
	legacy := &old.OCICluster{}
	restored := &next.OCICluster{}
	if err := scheme.Convert(source, legacy, nil); err != nil {
		t.Fatal(err)
	}
	var snapshot map[string]any
	if err := json.Unmarshal([]byte(legacy.Annotations[utilconversion.DataAnnotation]), &snapshot); err != nil {
		t.Fatal(err)
	}
	wantSnapshot := map[string]any{"status": map[string]any{"failureDomains": []any{map[string]any{"name": "z"}}}}
	if !reflect.DeepEqual(snapshot, wantSnapshot) {
		t.Fatalf("unexpected failure domain snapshot: %#v", snapshot)
	}
	if err := scheme.Convert(legacy, restored, nil); err != nil {
		t.Fatal(err)
	}
	if restored.Status.FailureDomains[0].Name != "a" || restored.Status.FailureDomains[1].ControlPlane != nil {
		t.Fatal("domain order or nil eligibility changed")
	}
	changed := legacy.Status.FailureDomains["z"]
	changed.ControlPlane = true
	changed.Attributes["unknown"] = "edited"
	legacy.Status.FailureDomains["z"] = changed
	if err := scheme.Convert(legacy, restored, nil); err != nil {
		t.Fatal(err)
	}
	domain := restored.Status.FailureDomains[1]
	if domain.ControlPlane == nil || !*domain.ControlPlane || domain.Attributes["unknown"] != "edited" {
		t.Fatal("stale preservation data replaced legacy edits")
	}
	source.Status.FailureDomains = append(source.Status.FailureDomains, source.Status.FailureDomains[0])
	if err := scheme.Convert(source, legacy, nil); err == nil {
		t.Fatal("duplicate names were silently collapsed")
	}
	want := clusterv1beta1.FailureDomains{
		"valid-domain":           {ControlPlane: true},
		strings.Repeat("a", 257): {Attributes: map[string]string{"oci-ad": "retained"}},
	}
	legacy = &old.OCICluster{Status: old.OCIClusterStatus{FailureDomains: maps.Clone(want)}}
	legacy.Status.FailureDomains[""] = clusterv1beta1.FailureDomainSpec{ControlPlane: true}
	if err := scheme.Convert(legacy, restored, nil); err != nil {
		t.Fatal(err)
	}
	roundTrip := &old.OCICluster{}
	if err := scheme.Convert(restored, roundTrip, nil); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(roundTrip.Status.FailureDomains, want) {
		t.Fatalf("legacy domain names changed after conversion: got %#v, want %#v", roundTrip.Status.FailureDomains, want)
	}
}

func TestLegacyConditionEditsRemainAuthoritative(t *testing.T) {
	scheme := conversionScheme(t)
	type modern interface {
		GetConditions() []metav1.Condition
		SetConditions([]metav1.Condition)
	}
	type legacy interface {
		SetV1Beta2Conditions([]metav1.Condition)
	}
	for _, fixture := range conversionFixtures() {
		source := fixture.next()
		writer, ok := source.(modern)
		if !ok {
			continue
		}
		t.Run(fixture.name, func(t *testing.T) {
			source.(metav1.Object).SetUID("same-uid")
			writer.SetConditions([]metav1.Condition{{Type: "Ready", Status: metav1.ConditionTrue, Reason: "Ready", ObservedGeneration: 3}})
			oldView, restored := fixture.old(), fixture.next()
			if err := scheme.Convert(source, oldView, nil); err != nil {
				t.Fatal(err)
			}
			current := []metav1.Condition{{Type: "Ready", Status: metav1.ConditionFalse, Reason: "CurrentObservation", Message: "edited through old API", ObservedGeneration: 7}}
			legacyCurrent := clusterv1beta1.Conditions{{Type: "ProviderComponent", Status: "False", Reason: "LegacyEdit", Severity: clusterv1beta1.ConditionSeverityWarning, Message: "full legacy diagnostics"}}
			oldWriter := oldView.(legacy)
			oldWriter.SetV1Beta2Conditions(current)
			reflect.ValueOf(oldView).Elem().FieldByName("Status").FieldByName("Conditions").Set(reflect.ValueOf(legacyCurrent))
			if err := scheme.Convert(oldView, restored, nil); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(restored.(modern).GetConditions(), current) {
				t.Fatal("carrier overwrote current modern observations")
			}
			conditions := restored.(interface{ GetV1Beta1Conditions() clusterv1.Conditions }).GetV1Beta1Conditions()
			var compatibility clusterv1beta1.Conditions
			clusterv1beta1.Convert_v1beta2_Deprecated_V1Beta1_Conditions_To_v1beta1_Conditions(&conditions, &compatibility)
			if !reflect.DeepEqual(compatibility, legacyCurrent) {
				t.Fatal("legacy severity/diagnostic edits were lost")
			}
		})
	}
}

func TestOKEAddonSnapshotDependsOnSpoke(t *testing.T) {
	scheme := hubScheme(t)
	hub := &next.OCIManagedControlPlane{}
	raw := []byte(`{"spec":{"version":"v1.34.0","addons":[{"name":"cni","version":"2.0"}]},"status":{"ready":true,"addonStatus":{"cni":{"currentlyInstalledVersion":"1.0"}}}}`)
	if err := json.Unmarshal(raw, hub); err != nil {
		t.Fatal(err)
	}
	v1 := &legacyapi.OCIManagedControlPlane{}
	if err := scheme.Convert(hub, v1, nil); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(v1.Annotations[utilconversion.DataAnnotation]), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"spec":   map[string]any{"addons": []any{map[string]any{"name": "cni", "version": "2.0"}}},
		"status": map[string]any{"addonStatus": map[string]any{"cni": map[string]any{"currentlyInstalledVersion": "1.0"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected v1 snapshot: %#v", got)
	}
	// A pre-bridge status writer can omit its entire typed status extension.
	v1.Status.V1Beta2 = nil
	restored := &next.OCIManagedControlPlane{}
	if err := scheme.Convert(v1, restored, nil); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(restored.Spec.Addons, hub.Spec.Addons) || !reflect.DeepEqual(restored.Status.AddonStatus, hub.Status.AddonStatus) {
		t.Fatal("v1 lost desired or observed add-on state")
	}
	v2 := &old.OCIManagedControlPlane{}
	if err := scheme.Convert(hub, v2, nil); err != nil {
		t.Fatal(err)
	}
	if _, ok := v2.Annotations[utilconversion.DataAnnotation]; ok {
		t.Fatal("v2 duplicated typed add-on fields")
	}
	restored = &next.OCIManagedControlPlane{}
	if err := scheme.Convert(v2, restored, nil); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(restored.Spec.Addons, hub.Spec.Addons) || !reflect.DeepEqual(restored.Status.AddonStatus, hub.Status.AddonStatus) {
		t.Fatal("v2 lost desired or observed add-on state")
	}
}

func TestStandardV1Beta3Preservation(t *testing.T) {
	scheme := hubScheme(t)
	for _, fixture := range conversionFixtures() {
		if usesDefaultTemplateConversion(fixture.name) {
			continue
		}
		for _, version := range []string{"v1beta1", "v1beta2"} {
			t.Run(fixture.name+"/"+version, func(t *testing.T) {
				source, restored := fixture.next(), fixture.next()
				oldView, err := scheme.New(schema.GroupVersionKind{Group: old.GroupVersion.Group, Version: version, Kind: fixture.name})
				if err != nil {
					t.Fatal(err)
				}
				source.(metav1.Object).SetAnnotations(map[string]string{"ordinary": "retained"})
				before := source.DeepCopyObject()
				if err := scheme.Convert(source, oldView, nil); err != nil {
					t.Fatal(err)
				}
				annotations := oldView.(metav1.Object).GetAnnotations()
				if !reflect.DeepEqual(annotations, map[string]string{"ordinary": "retained"}) {
					t.Fatal("fully representable object acquired a snapshot or lost ordinary annotations")
				}
				oldBefore := oldView.DeepCopyObject()
				if err := scheme.Convert(oldView, restored, nil); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(source, before) || !reflect.DeepEqual(oldView, oldBefore) {
					t.Fatal("standard helpers mutated a conversion input")
				}
				if restored.(metav1.Object).GetAnnotations()[utilconversion.DataAnnotation] != "" {
					t.Fatal("up-conversion did not consume the snapshot")
				}
				oldView.(metav1.Object).SetAnnotations(map[string]string{utilconversion.DataAnnotation: `{"apiVersion":"infrastructure.cluster.x-k8s.io/v1beta3","status":`})
				if err := scheme.Convert(oldView, restored, nil); err == nil {
					t.Fatal("accepted corrupt preservation data")
				}
				source.(metav1.Object).SetAnnotations(map[string]string{"ordinary": strings.Repeat("x", 256*1024)})
				if err := scheme.Convert(source, oldView, nil); err == nil {
					t.Fatal("accepted an oversized aggregate annotation payload")
				}
			})
		}
	}
}

func TestHubSnapshotOmitsTypedConditions(t *testing.T) {
	scheme := conversionScheme(t)
	for _, fixture := range conversionFixtures() {
		if strings.HasSuffix(fixture.name, "Template") {
			continue
		}
		t.Run(fixture.name, func(t *testing.T) {
			source, oldView, restored := fixture.next(), fixture.old(), fixture.next()
			source.(metav1.Object).SetAnnotations(map[string]string{"ordinary": strings.Repeat("a", 120000)})
			var conditions []metav1.Condition
			for i := 0; i < 20; i++ {
				conditions = append(conditions, metav1.Condition{
					Type: string(rune('A'+i)) + "Ready", Status: metav1.ConditionTrue,
					Reason: "Ready", Message: strings.Repeat("m", 10000),
					LastTransitionTime: metav1.NewTime(time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)),
				})
			}
			source.(interface{ SetConditions([]metav1.Condition) }).SetConditions(conditions)
			before := canonicalObjectJSON(t, source)
			if err := scheme.Convert(source, oldView, nil); err != nil {
				t.Fatal(err)
			}
			if _, exists := oldView.(metav1.Object).GetAnnotations()[utilconversion.DataAnnotation]; exists {
				t.Fatal("typed conditions acquired a conversion snapshot")
			}
			if err := scheme.Convert(oldView, restored, nil); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, canonicalObjectJSON(t, restored)) {
				t.Fatal("removing the redundant snapshot lost typed status")
			}
		})
	}
}

func TestTemplatesUseTypedFieldsWithoutSnapshots(t *testing.T) {
	scheme := conversionScheme(t)
	for _, fixture := range conversionFixtures() {
		if !strings.HasSuffix(fixture.name, "Template") || fixture.name == "OCIClusterTemplate" {
			continue
		}
		t.Run(fixture.name, func(t *testing.T) {
			source, oldView, restored := fixture.next(), fixture.old(), fixture.next()
			source.(metav1.Object).SetAnnotations(map[string]string{
				"ordinary": "retained", utilconversion.DataAnnotation: "obsolete",
			})
			template := reflect.ValueOf(source).Elem().FieldByName("Spec").FieldByName("Template")
			metadata := template.FieldByName("ObjectMeta").Addr().Interface().(*clusterv1beta1.ObjectMeta)
			metadata.Labels = map[string]string{"team": "current"}
			metadata.Annotations = map[string]string{
				"note": "current", utilconversion.DataAnnotation: "generated-object-intent",
			}
			before := source.DeepCopyObject()
			if err := scheme.Convert(source, oldView, nil); err != nil {
				t.Fatal(err)
			}
			wantAnnotations := map[string]string{"ordinary": "retained"}
			if !reflect.DeepEqual(oldView.(metav1.Object).GetAnnotations(), wantAnnotations) {
				t.Fatal("template conversion retained or created a redundant snapshot")
			}
			if !reflect.DeepEqual(source, before) {
				t.Fatal("down-conversion mutated its input")
			}
			convertedMetadata := reflect.ValueOf(oldView).Elem().FieldByName("Spec").FieldByName("Template").FieldByName("ObjectMeta").Interface().(clusterv1beta1.ObjectMeta)
			if !reflect.DeepEqual(convertedMetadata.Labels, metadata.Labels) || !reflect.DeepEqual(convertedMetadata.Annotations, metadata.Annotations) {
				t.Fatal("typed template metadata or its arbitrary annotation keys were lost")
			}

			// Model an independently read old view with current edits and an
			// obsolete annotation. No annotation content is needed for this route.
			oldView = oldView.DeepCopyObject()
			oldMetadata := reflect.ValueOf(oldView).Elem().FieldByName("Spec").FieldByName("Template").FieldByName("ObjectMeta").Addr().Interface().(*clusterv1beta1.ObjectMeta)
			oldMetadata.Labels = map[string]string{"team": "edited"}
			oldMetadata.Annotations = nil
			oldView.(metav1.Object).SetAnnotations(map[string]string{
				"ordinary": "retained", utilconversion.DataAnnotation: "unused, invalid snapshot",
			})
			oldBefore := oldView.DeepCopyObject()
			if err := scheme.Convert(oldView, restored, nil); err != nil {
				t.Fatal(err)
			}
			actual := reflect.ValueOf(restored).Elem().FieldByName("Spec").FieldByName("Template").FieldByName("ObjectMeta").Interface().(clusterv1beta1.ObjectMeta)
			if !reflect.DeepEqual(actual.Labels, oldMetadata.Labels) || actual.Annotations != nil {
				t.Fatal("typed template edits or explicit clearing were lost")
			}
			if !reflect.DeepEqual(restored.(metav1.Object).GetAnnotations(), wantAnnotations) || !reflect.DeepEqual(oldView, oldBefore) {
				t.Fatal("up-conversion lost ordinary metadata or mutated its input")
			}
			source.(metav1.Object).SetAnnotations(map[string]string{"ordinary": strings.Repeat("x", 256*1024)})
			if err := scheme.Convert(source, oldView, nil); err == nil {
				t.Fatal("accepted oversized ordinary annotations")
			}
		})
	}
}

func TestHistoricalV1Beta2Snapshots(t *testing.T) {
	scheme := conversionScheme(t)
	for _, fixture := range conversionFixtures() {
		t.Run(fixture.name, func(t *testing.T) {
			for _, withVersion := range []bool{false, true} {
				source, restored := fixture.old(), fixture.next()
				historical := fixture.old()
				if withVersion {
					historical.GetObjectKind().SetGroupVersionKind(old.GroupVersion.WithKind(fixture.name))
				}
				status := reflect.ValueOf(historical).Elem().FieldByName("Status")
				if status.IsValid() {
					status.FieldByName("Ready").SetBool(true)
					if domains := status.FieldByName("FailureDomains"); domains.IsValid() {
						domains.Set(reflect.ValueOf(clusterv1beta1.FailureDomains{"old-domain": {ControlPlane: true}}))
					}
				}
				if err := utilconversion.MarshalData(historical.(metav1.Object), source.(metav1.Object)); err != nil {
					t.Fatal(err)
				}
				before := source.DeepCopyObject()
				if err := scheme.Convert(source, restored, nil); err != nil {
					t.Fatal("historical map-shaped snapshot was decoded as v3:", err)
				}
				if !reflect.DeepEqual(source, before) {
					t.Fatal("conversion consumed the historical input annotation")
				}
				current := reflect.ValueOf(restored).Elem().FieldByName("Status")
				if current.IsValid() && (current.FieldByName("Ready").Bool() || !current.FieldByName("Initialization").Field(0).IsNil()) {
					t.Fatal("historical snapshot replaced current legacy observations")
				}
			}
		})
	}
}
