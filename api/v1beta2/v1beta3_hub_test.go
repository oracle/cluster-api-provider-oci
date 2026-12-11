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
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	old1 "github.com/oracle/cluster-api-provider-oci/api/v1beta1"
	old2 "github.com/oracle/cluster-api-provider-oci/api/v1beta2"
	next "github.com/oracle/cluster-api-provider-oci/api/v1beta3"
	exp1 "github.com/oracle/cluster-api-provider-oci/exp/api/v1beta1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	utilconversion "sigs.k8s.io/cluster-api/util/conversion"
	"sigs.k8s.io/controller-runtime/pkg/conversion"
	"sigs.k8s.io/randfill"
)

func hubScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := conversionScheme(t)
	if err := exp1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	return scheme
}

// These four CRDs use Kubernetes' default conversion between the served versions.
func usesDefaultTemplateConversion(kind string) bool {
	return strings.HasSuffix(kind, "Template") && kind != "OCIClusterTemplate"
}

func TestThreeVersionHubRoundTrips(t *testing.T) {
	scheme := hubScheme(t)
	fill := randfill.New().NilChance(.3).NumElements(0, 3).Funcs(
		func(value *metav1.ObjectMeta, c randfill.Continue) {
			*value = metav1.ObjectMeta{Name: "resource", Namespace: "default", UID: "same-resource", Annotations: map[string]string{"ordinary": "retained"}}
		},
		func(value *metav1.Time, c randfill.Continue) {
			*value = metav1.NewTime(time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC))
		},
		func(value *apiextensionsv1.JSON, c randfill.Continue) {
			value.Raw = []byte(`{"large":9007199254740993,"nested":[true,null]}`)
		},
		func(value *runtime.RawExtension, c randfill.Continue) { value.Raw = []byte(`{"value":true}`) },
		func(value *[]clusterv1.FailureDomain, c randfill.Continue) {
			c.FillNoCustom(value)
			for i := range *value {
				(*value)[i].Name = fmt.Sprintf("domain-%03d", i)
			}
		},
	)
	for _, fixture := range conversionFixtures() {
		t.Run(fixture.name, func(t *testing.T) {
			for iteration := 0; iteration < 25; iteration++ {
				source := fixture.next().(conversion.Hub)
				fill.Fill(source)
				expected := canonicalObjectJSON(t, source)
				current := source
				for _, version := range []string{"v1beta1", "v1beta2"} {
					object, err := scheme.New(old2.GroupVersion.WithKind(fixture.name))
					if err != nil {
						t.Fatal(err)
					}
					if version == "v1beta1" {
						object, err = scheme.New(old1.GroupVersion.WithKind(fixture.name))
						if err != nil {
							t.Fatal(err)
						}
					}
					spoke := object.(conversion.Convertible)
					if _, secondHub := object.(conversion.Hub); secondHub {
						t.Fatal("retained API is still a second hub")
					}
					if err := spoke.ConvertFrom(current); err != nil {
						t.Fatal(err)
					}
					before := spoke.DeepCopyObject()
					restored := fixture.next().(conversion.Hub)
					if err := spoke.ConvertTo(restored); err != nil {
						t.Fatal(err)
					}
					if !reflect.DeepEqual(spoke, before) {
						t.Fatal("conversion mutated its source")
					}
					if version == "v1beta1" && usesDefaultTemplateConversion(fixture.name) {
						// The v1 schema can express only a subset of the hub spec.
						// Every field in that typed v1 projection must round-trip.
						again := spoke.DeepCopyObject().(conversion.Convertible)
						if err := again.ConvertFrom(restored); err != nil {
							t.Fatal(err)
						}
						if !bytes.Equal(canonicalObjectJSON(t, before), canonicalObjectJSON(t, again)) {
							t.Fatal("typed v1 template changed on round trip")
						}
						continue
					}
					if got := canonicalObjectJSON(t, restored); !bytes.Equal(expected, got) {
						t.Fatalf("iteration %d through %s changed fields:\nwant %s\n got %s", iteration, version, expected, got)
					}
					current = restored
				}
				if got := canonicalObjectJSON(t, source); !bytes.Equal(expected, got) {
					t.Fatal("hub input mutated")
				}
			}
		})
	}
}

func TestHistoricalSnapshotsThroughV1HubRoutes(t *testing.T) {
	scheme := hubScheme(t)
	for _, fixture := range conversionFixtures() {
		if usesDefaultTemplateConversion(fixture.name) {
			continue
		} // Phase 1 never wrote snapshots for these kinds.
		t.Run(fixture.name, func(t *testing.T) {
			old := fixture.old().(conversion.Convertible)
			spec := map[string]interface{}{
				"availabilityDomains": map[string]interface{}{"AD-1": map[string]interface{}{"name": "AD-1", "faultDomains": []interface{}{"FD-1"}}},
				"clientOverrides":     map[string]interface{}{"computeClientUrl": "https://example.invalid"},
				"hostUrl":             map[string]interface{}{"computeClientUrl": "https://example.invalid"},
				"networkSpec":         map[string]interface{}{"vcn": map[string]interface{}{"natGateway": map[string]interface{}{"skip": true}, "networkSecurityGroup": map[string]interface{}{"skip": true}}, "apiServerLoadBalancer": map[string]interface{}{"loadBalancerType": "lb"}},
				"clusterType":         "ENHANCED_CLUSTER", "addons": []interface{}{map[string]interface{}{"name": "cni", "version": "1"}},
				"nodePoolCyclingDetails": map[string]interface{}{"isNodeCyclingEnabled": true, "maximumSurge": "1"},
			}
			if strings.HasSuffix(fixture.name, "Template") {
				spec = map[string]interface{}{"template": map[string]interface{}{"spec": spec}}
			}
			rawSpec, err := json.Marshal(map[string]interface{}{"spec": spec})
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(rawSpec, old); err != nil {
				t.Fatal(err)
			}
			hub := fixture.next().(conversion.Hub)
			if err := old.ConvertTo(hub); err != nil {
				t.Fatal(err)
			}
			object, err := scheme.New(old1.GroupVersion.WithKind(fixture.name))
			if err != nil {
				t.Fatal(err)
			}
			spoke := object.(conversion.Convertible)
			if err := spoke.ConvertFrom(hub); err != nil {
				t.Fatal(err)
			}
			for _, version := range []string{"", "v1beta2"} {
				old.GetObjectKind().SetGroupVersionKind(old2.GroupVersion.WithKind(fixture.name))
				if version == "" {
					old.GetObjectKind().SetGroupVersionKind(old2.GroupVersion.WithKind(""))
					old.(metav1.Object).SetAnnotations(nil)
				}
				// Historical snapshots can omit TypeMeta entirely.
				raw, err := json.Marshal(old)
				if err != nil {
					t.Fatal(err)
				}
				var historical map[string]json.RawMessage
				if err := json.Unmarshal(raw, &historical); err != nil {
					t.Fatal(err)
				}
				if version == "" {
					delete(historical, "apiVersion")
					delete(historical, "kind")
				}
				raw, err = json.Marshal(historical)
				if err != nil {
					t.Fatal(err)
				}
				spoke.(metav1.Object).SetAnnotations(map[string]string{utilconversion.DataAnnotation: string(raw)})
				restored := fixture.next().(conversion.Hub)
				if err := spoke.ConvertTo(restored); err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(canonicalObjectJSON(t, hub), canonicalObjectJSON(t, restored)) {
					t.Fatal("historical snapshot lost provider settings")
				}

			}
		})
	}
}

func TestConversionAcceptsDeprecatedNSGRuleIDs(t *testing.T) {
	scheme := hubScheme(t)
	for _, kind := range []string{"OCICluster", "OCIManagedCluster", "OCIClusterTemplate", "OCIManagedClusterTemplate"} {
		for _, direction := range []string{"ingressRules", "egressRules"} {
			t.Run(kind+"/"+direction, func(t *testing.T) {
				object, err := scheme.New(old1.GroupVersion.WithKind(kind))
				if err != nil {
					t.Fatal(err)
				}
				spec := map[string]interface{}{"networkSpec": map[string]interface{}{"vcn": map[string]interface{}{"networkSecurityGroups": []interface{}{map[string]interface{}{"name": "worker", direction: []interface{}{map[string]interface{}{"id": "legacy-rule-id"}}}}}}}
				if len(kind) > 8 && kind[len(kind)-8:] == "Template" {
					spec = map[string]interface{}{"template": map[string]interface{}{"spec": spec}}
				}
				raw, err := json.Marshal(map[string]interface{}{"spec": spec})
				if err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(raw, object); err != nil {
					t.Fatal(err)
				}
				hub, err := scheme.New(next.GroupVersion.WithKind(kind))
				if err != nil {
					t.Fatal(err)
				}
				if err := object.(conversion.Convertible).ConvertTo(hub.(conversion.Hub)); err != nil {
					t.Fatalf("deprecated NSG rule ID prevented conversion: %v", err)
				}
			})
		}
	}
}

func TestHubListsReplaceReusedItems(t *testing.T) {
	scheme := hubScheme(t)
	for _, fixture := range conversionFixtures() {
		t.Run(fixture.name, func(t *testing.T) {
			for _, version := range []string{"v1beta1", "v1beta2"} {
				old, err := scheme.New(old2.GroupVersion.WithKind(fixture.name + "List"))
				if err != nil {
					t.Fatal(err)
				}
				if version == "v1beta1" {
					old, err = scheme.New(old1.GroupVersion.WithKind(fixture.name + "List"))
					if err != nil {
						t.Fatal(err)
					}
				}
				hub, err := scheme.New(next.GroupVersion.WithKind(fixture.name + "List"))
				if err != nil {
					t.Fatal(err)
				}
				items := reflect.ValueOf(hub).Elem().FieldByName("Items")
				items.Set(reflect.MakeSlice(items.Type(), 1, 1))
				if err := old.(conversion.Convertible).ConvertFrom(hub.(conversion.Hub)); err != nil {
					t.Fatal(err)
				}
				items.Set(reflect.MakeSlice(items.Type(), 0, 0))
				if err := old.(conversion.Convertible).ConvertFrom(hub.(conversion.Hub)); err != nil {
					t.Fatal(err)
				}
				if reflect.ValueOf(old).Elem().FieldByName("Items").Len() != 0 {
					t.Fatal("list conversion retained stale items")
				}
			}
		})
	}
}

func TestTypedInitializationBridgeAuthority(t *testing.T) {
	scheme := hubScheme(t)
	for _, fixture := range conversionFixtures() {
		if _, exists := reflect.TypeOf(fixture.old()).Elem().FieldByName("Status"); !exists {
			continue
		}
		t.Run(fixture.name, func(t *testing.T) {
			for _, state := range []string{"absent-not-ready", "absent-ready", "present-nil", "present-false", "present-true"} {
				t.Run(state, func(t *testing.T) {
					source, target := fixture.old(), fixture.next()
					status := reflect.ValueOf(source).Elem().FieldByName("Status")
					ready := state != "absent-not-ready"
					status.FieldByName("Ready").SetBool(ready)
					if field := status.FieldByName("Initialized"); field.IsValid() {
						field.SetBool(ready)
					}
					if strings.HasPrefix(state, "present-") {
						bridge := status.FieldByName("V1Beta2")
						bridge.Set(reflect.New(bridge.Type().Elem()))
						initialization := bridge.Elem().FieldByName("Initialization")
						initialization.Set(reflect.New(initialization.Type().Elem()))
						if state != "present-nil" {
							value := state == "present-true"
							initialization.Elem().Field(0).Set(reflect.ValueOf(&value))
						}
					}
					// Forged status in the snapshot cannot establish or replace typed history.
					forged := fixture.next()
					forged.(metav1.Object).SetAnnotations(nil)
					forgedStatus := reflect.ValueOf(forged).Elem().FieldByName("Status")
					value := true
					forgedStatus.FieldByName("Initialization").Field(0).Set(reflect.ValueOf(&value))
					if err := utilconversion.MarshalData(forged.(metav1.Object), source.(metav1.Object)); err != nil {
						t.Fatal(err)
					}
					annotations := source.(metav1.Object).GetAnnotations()
					var payload map[string]interface{}
					if err := json.Unmarshal([]byte(annotations[utilconversion.DataAnnotation]), &payload); err != nil {
						t.Fatal(err)
					}
					payload["apiVersion"] = next.GroupVersion.String()
					raw, err := json.Marshal(payload)
					if err != nil {
						t.Fatal(err)
					}
					annotations[utilconversion.DataAnnotation] = string(raw)
					if err := scheme.Convert(source, target, nil); err != nil {
						t.Fatal(err)
					}
					actual := reflect.ValueOf(target).Elem().FieldByName("Status").FieldByName("Initialization").Field(0)
					switch state {
					case "absent-not-ready", "present-nil":
						if !actual.IsNil() {
							t.Fatal("snapshot or compatibility Ready replaced explicit/absent history")
						}
					case "present-false":
						if actual.IsNil() || actual.Elem().Bool() {
							t.Fatal("typed false was replaced")
						}
					default:
						if actual.IsNil() || !actual.Elem().Bool() {
							t.Fatal("authoritative completion was lost")
						}
					}
				})
			}
		})
	}
}
