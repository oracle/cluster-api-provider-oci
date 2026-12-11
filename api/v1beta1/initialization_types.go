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

package v1beta1

// ResourceInitializationStatus retains the provisioning milestone in legacy storage.
type ResourceInitializationStatus struct {
	// +optional
	Provisioned *bool `json:"provisioned,omitempty"`
}

// ControlPlaneInitializationStatus retains control-plane initialization in legacy storage.
type ControlPlaneInitializationStatus struct {
	// +optional
	ControlPlaneInitialized *bool `json:"controlPlaneInitialized,omitempty"`
}

// AddonStatus defines the status of an Addon.
type AddonStatus struct {
	// Version represents the version of the addon.
	// +optional
	CurrentlyInstalledVersion *string `json:"currentlyInstalledVersion,omitempty"`

	// AddonError defines the error encountered by the Addon.
	// +optional
	AddonError *AddonError `json:"addonError,omitempty"`

	// LifecycleState defines the lifecycle state of the addon.
	// +optional
	LifecycleState *string `json:"lifecycleState,omitempty"`
}

type AddonError struct {
	// Code defines a  short error code that defines the upstream error, meant for programmatic parsing.
	// +optional
	Code *string `json:"code,omitempty"`

	// Message defines a human-readable error string of the upstream error.
	// +optional
	Message *string `json:"message,omitempty"`

	// Status defines the status of the HTTP response encountered in the upstream error.
	// +optional
	Status *string `json:"status,omitempty"`
}
