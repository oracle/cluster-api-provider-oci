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

// Package conversion provides shared helpers for API conversion.
package conversion

import (
	"fmt"

	apivalidation "k8s.io/apimachinery/pkg/api/validation"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation/field"
	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	utilconversion "sigs.k8s.io/cluster-api/util/conversion"
)

// snapshot uses the hub's JSON paths so older, full snapshots remain readable.
type snapshot struct {
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              map[string]any `json:"spec,omitempty"`
	Status            map[string]any `json:"status,omitempty"`
}

// MarshalSnapshot replaces the conversion annotation with the selected spec and status fields.
func MarshalSnapshot(to metav1.Object, spec, status map[string]any) error {
	delete(to.GetAnnotations(), utilconversion.DataAnnotation)
	if len(spec) > 0 || len(status) > 0 {
		if err := utilconversion.MarshalDataUnsafeNoCopy(&snapshot{Spec: spec, Status: status}, to); err != nil {
			return err
		}
	}
	return ValidateAnnotations(to)
}

// StatusSnapshot preserves empty deprecated containers and unset failure-domain
// eligibility. The actual conditions, failure messages and domains are typed in both spokes.
func StatusSnapshot(keepDeprecated, hasV1Beta1 bool, domains []clusterv1.FailureDomain) map[string]any {
	status := map[string]any{}
	if keepDeprecated {
		deprecated := map[string]any{}
		if hasV1Beta1 {
			deprecated["v1beta1"] = map[string]any{}
		}
		status["deprecated"] = deprecated
	}
	var unset []map[string]string
	for _, domain := range domains {
		if domain.ControlPlane == nil {
			unset = append(unset, map[string]string{"name": domain.Name})
		}
	}
	if len(unset) > 0 {
		status["failureDomains"] = unset
	}
	return status
}

// ValidateAnnotations rejects snapshots which exceed Kubernetes' annotation limit.
func ValidateAnnotations(to metav1.Object) error {
	if errs := apivalidation.ValidateAnnotations(to.GetAnnotations(), field.NewPath("metadata", "annotations")); len(errs) > 0 {
		return fmt.Errorf("conversion data is not representable in annotations: %w", errs.ToAggregate())
	}
	return nil
}

// Initialization seeds a milestone from an authoritative legacy readiness value.
func Initialization(legacyReady bool) *bool {
	if !legacyReady {
		return nil
	}
	initialized := true
	return &initialized
}

// AddInitializationSnapshot records each explicit milestone. RestoreInitialization
// decides whether the snapshot applies when a legacy client writes the object back.
func AddInitializationSnapshot(status map[string]any, field string, milestone *bool) {
	if milestone != nil {
		status["initialization"] = map[string]bool{field: *milestone}
	}
}

// RestoreInitialization restores data that the legacy boolean did not carry.
// Parent pools can retain completed provisioning while legacy readiness is false.
func RestoreInitialization(milestone **bool, saved *bool, parentPool bool) {
	if *milestone == nil && saved != nil && (parentPool || !*saved) {
		*milestone = CloneBool(saved)
	}
}

// CloneBool prevents conversions from sharing mutable initialization state.
func CloneBool(in *bool) *bool {
	if in == nil {
		return nil
	}
	value := *in
	return &value
}

// CloneSlice preserves nil versus empty slices while breaking slice aliasing.
func CloneSlice[T any](in []T) []T {
	if in == nil {
		return nil
	}
	out := make([]T, len(in))
	copy(out, in)
	return out
}

// CloneMap preserves nil versus empty string maps.
func CloneMap(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

// LegacyConditionsToV1Beta2 converts the legacy condition Go representation without changing its wire fields.
func LegacyConditionsToV1Beta2(in clusterv1beta1.Conditions) clusterv1.Conditions {
	if in == nil {
		return nil
	}
	var out clusterv1.Conditions
	clusterv1beta1.Convert_v1beta1_Conditions_To_v1beta2_Deprecated_V1Beta1_Conditions(&in, &out)
	return out
}

// LegacyConditionsToV1Beta1 restores conditions for retained provider APIs.
func LegacyConditionsToV1Beta1(in clusterv1.Conditions) clusterv1beta1.Conditions {
	if in == nil {
		return nil
	}
	var out clusterv1beta1.Conditions
	clusterv1beta1.Convert_v1beta2_Deprecated_V1Beta1_Conditions_To_v1beta1_Conditions(&in, &out)
	return out
}
