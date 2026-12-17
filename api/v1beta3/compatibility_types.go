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

package v1beta3

import (
	legacy "sigs.k8s.io/cluster-api/api/core/v1beta2"
)

// OCIClusterInitializationStatus records completed initialization for this resource.
// +kubebuilder:validation:MinProperties=1
type OCIClusterInitializationStatus struct {
	// Provisioned is true once initialization has completed for this resource UID.
	// +optional
	Provisioned *bool `json:"provisioned,omitempty"`
}

// OCIClusterDeprecatedStatus contains compatibility data for older API versions.
type OCIClusterDeprecatedStatus struct {
	// V1Beta1 preserves the legacy condition and diagnostic representation.
	// +optional
	V1Beta1 *OCIClusterV1Beta1DeprecatedStatus `json:"v1beta1,omitempty"`
}

// OCIClusterV1Beta1DeprecatedStatus preserves legacy observations without changing their semantics.
type OCIClusterV1Beta1DeprecatedStatus struct {
	// Conditions preserves legacy severity and diagnostics.
	// +optional
	Conditions legacy.Conditions `json:"conditions,omitempty"`
}

// OCIMachineInitializationStatus records completed initialization for this resource.
// +kubebuilder:validation:MinProperties=1
type OCIMachineInitializationStatus struct {
	// Provisioned is true once initialization has completed for this resource UID.
	// +optional
	Provisioned *bool `json:"provisioned,omitempty"`
}

// OCIMachineDeprecatedStatus contains compatibility data for older API versions.
type OCIMachineDeprecatedStatus struct {
	// V1Beta1 preserves the legacy condition and diagnostic representation.
	// +optional
	V1Beta1 *OCIMachineV1Beta1DeprecatedStatus `json:"v1beta1,omitempty"`
}

// OCIMachineV1Beta1DeprecatedStatus preserves legacy observations without changing their semantics.
type OCIMachineV1Beta1DeprecatedStatus struct {
	// Conditions preserves legacy severity and diagnostics.
	// +optional
	Conditions legacy.Conditions `json:"conditions,omitempty"`
}

// OCIManagedClusterInitializationStatus records completed initialization for this resource.
// +kubebuilder:validation:MinProperties=1
type OCIManagedClusterInitializationStatus struct {
	// Provisioned is true once initialization has completed for this resource UID.
	// +optional
	Provisioned *bool `json:"provisioned,omitempty"`
}

// OCIManagedClusterDeprecatedStatus contains compatibility data for older API versions.
type OCIManagedClusterDeprecatedStatus struct {
	// V1Beta1 preserves the legacy condition and diagnostic representation.
	// +optional
	V1Beta1 *OCIManagedClusterV1Beta1DeprecatedStatus `json:"v1beta1,omitempty"`
}

// OCIManagedClusterV1Beta1DeprecatedStatus preserves legacy observations without changing their semantics.
type OCIManagedClusterV1Beta1DeprecatedStatus struct {
	// Conditions preserves legacy severity and diagnostics.
	// +optional
	Conditions legacy.Conditions `json:"conditions,omitempty"`
}

// OCIManagedControlPlaneInitializationStatus records completed initialization for this resource.
// +kubebuilder:validation:MinProperties=1
type OCIManagedControlPlaneInitializationStatus struct {
	// ControlPlaneInitialized is true once initialization has completed for this resource UID.
	// +optional
	ControlPlaneInitialized *bool `json:"controlPlaneInitialized,omitempty"`
}

// OCIManagedControlPlaneDeprecatedStatus contains compatibility data for older API versions.
type OCIManagedControlPlaneDeprecatedStatus struct {
	// V1Beta1 preserves the legacy condition and diagnostic representation.
	// +optional
	V1Beta1 *OCIManagedControlPlaneV1Beta1DeprecatedStatus `json:"v1beta1,omitempty"`
}

// OCIManagedControlPlaneV1Beta1DeprecatedStatus preserves legacy observations without changing their semantics.
type OCIManagedControlPlaneV1Beta1DeprecatedStatus struct {
	// Conditions preserves legacy severity and diagnostics.
	// +optional
	Conditions legacy.Conditions `json:"conditions,omitempty"`
}
