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
	"sigs.k8s.io/cluster-api/api/deprecated/errors"
)

// OCIMachinePoolInitializationStatus records completed initialization for this resource.
// +kubebuilder:validation:MinProperties=1
type OCIMachinePoolInitializationStatus struct {
	// Provisioned is true once initialization has completed for this resource UID.
	// +optional
	Provisioned *bool `json:"provisioned,omitempty"`
}

// OCIMachinePoolDeprecatedStatus contains compatibility data for older API versions.
type OCIMachinePoolDeprecatedStatus struct {
	// V1Beta1 preserves the legacy condition and diagnostic representation.
	// +optional
	V1Beta1 *OCIMachinePoolV1Beta1DeprecatedStatus `json:"v1beta1,omitempty"`
}

// OCIMachinePoolV1Beta1DeprecatedStatus preserves legacy observations without changing their semantics.
type OCIMachinePoolV1Beta1DeprecatedStatus struct {
	// Conditions preserves legacy severity and diagnostics.
	// +optional
	Conditions legacy.Conditions `json:"conditions,omitempty"`
	// +optional
	FailureReason *string `json:"failureReason,omitempty"`
	// +optional
	FailureMessage *string `json:"failureMessage,omitempty"`
}

// OCIManagedMachinePoolInitializationStatus records completed initialization for this resource.
// +kubebuilder:validation:MinProperties=1
type OCIManagedMachinePoolInitializationStatus struct {
	// Provisioned is true once initialization has completed for this resource UID.
	// +optional
	Provisioned *bool `json:"provisioned,omitempty"`
}

// OCIManagedMachinePoolDeprecatedStatus contains compatibility data for older API versions.
type OCIManagedMachinePoolDeprecatedStatus struct {
	// V1Beta1 preserves the legacy condition and diagnostic representation.
	// +optional
	V1Beta1 *OCIManagedMachinePoolV1Beta1DeprecatedStatus `json:"v1beta1,omitempty"`
}

// OCIManagedMachinePoolV1Beta1DeprecatedStatus preserves legacy observations without changing their semantics.
type OCIManagedMachinePoolV1Beta1DeprecatedStatus struct {
	// Conditions preserves legacy severity and diagnostics.
	// +optional
	Conditions legacy.Conditions `json:"conditions,omitempty"`
	// +optional
	FailureReason *string `json:"failureReason,omitempty"`
	// +optional
	FailureMessages []string `json:"failureMessages,omitempty"`
}

// OCIVirtualMachinePoolInitializationStatus records completed initialization for this resource.
// +kubebuilder:validation:MinProperties=1
type OCIVirtualMachinePoolInitializationStatus struct {
	// Provisioned is true once initialization has completed for this resource UID.
	// +optional
	Provisioned *bool `json:"provisioned,omitempty"`
}

// OCIVirtualMachinePoolDeprecatedStatus contains compatibility data for older API versions.
type OCIVirtualMachinePoolDeprecatedStatus struct {
	// V1Beta1 preserves the legacy condition and diagnostic representation.
	// +optional
	V1Beta1 *OCIVirtualMachinePoolV1Beta1DeprecatedStatus `json:"v1beta1,omitempty"`
}

// OCIVirtualMachinePoolV1Beta1DeprecatedStatus preserves legacy observations without changing their semantics.
type OCIVirtualMachinePoolV1Beta1DeprecatedStatus struct {
	// Conditions preserves legacy severity and diagnostics.
	// +optional
	Conditions legacy.Conditions `json:"conditions,omitempty"`
	// +optional
	FailureReason *errors.MachinePoolStatusFailure `json:"failureReason,omitempty"`
	// +optional
	FailureMessages []string `json:"failureMessages,omitempty"`
}

// OCIMachinePoolMachineInitializationStatus records completed initialization for this resource.
// +kubebuilder:validation:MinProperties=1
type OCIMachinePoolMachineInitializationStatus struct {
	// Provisioned is true once initialization has completed for this resource UID.
	// +optional
	Provisioned *bool `json:"provisioned,omitempty"`
}

// OCIMachinePoolMachineDeprecatedStatus contains compatibility data for older API versions.
type OCIMachinePoolMachineDeprecatedStatus struct {
	// V1Beta1 preserves the legacy condition and diagnostic representation.
	// +optional
	V1Beta1 *OCIMachinePoolMachineV1Beta1DeprecatedStatus `json:"v1beta1,omitempty"`
}

// OCIMachinePoolMachineV1Beta1DeprecatedStatus preserves legacy observations without changing their semantics.
type OCIMachinePoolMachineV1Beta1DeprecatedStatus struct {
	// Conditions preserves legacy severity and diagnostics.
	// +optional
	Conditions legacy.Conditions `json:"conditions,omitempty"`
}
