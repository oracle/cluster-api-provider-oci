/*
Copyright (c) 2022 Oracle and/or its affiliates.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1beta2

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
)

// +kubebuilder:object:generate=true
// +groupName=infrastructure.cluster.x-k8s.io

const (
	Managed     MachineTypeEnum = "MANAGED_TYPE"
	Virtual     MachineTypeEnum = "VIRTUAL_TYPE"
	SelfManaged MachineTypeEnum = "SELF_MANAGED_TYPE"
	// MachinePoolMachineFinalizer is the finalizer for managed machine pool.
	MachinePoolMachineFinalizer = "ocimachinepoolmachine.infrastructure.cluster.x-k8s.io"
)

type MachineTypeEnum string

// OCIMachinePoolMachineSpec defines the desired state of OCIMachinePoolMachine
type OCIMachinePoolMachineSpec struct {
	// ProviderID is Oracle Cloud Identifier of the associated instance.
	// +optional
	ProviderID *string `json:"providerID,omitempty"`

	// OCID is the OCID of the associated instance.
	// +optional
	OCID *string `json:"ocid,omitempty"`

	// InstanceName is the name of the instance.
	// +optional
	InstanceName *string `json:"instanceName,omitempty"`

	// MachineType is the type of the machine.
	MachineType MachineTypeEnum `json:"machineType,omitempty"`
}

// OCIMachinePoolMachineStatus defines the observed state of OCIMachinePoolMachine
// +k8s:conversion-gen=false
type OCIMachinePoolMachineStatus struct {
	// Flag set to true when machine is ready.
	// +optional
	Ready bool `json:"ready,omitempty"`

	// Conditions defines current service state of the OCIMachinePool.
	// +optional
	Conditions clusterv1beta1.Conditions `json:"conditions,omitempty"`

	// V1Beta2 groups the fields used for the CAPI v1beta2 contract transition.
	// +optional
	V1Beta2 *OCIMachinePoolMachineV1Beta2Status `json:"v1beta2,omitempty"`
}

// OCIMachinePoolMachineV1Beta2Status groups the standard conditions used during the CAPI v1beta2 contract transition.
type OCIMachinePoolMachineV1Beta2Status struct {
	// Initialization retains completed initialization independently of current health.
	// +optional
	Initialization *PoolInitializationStatus `json:"initialization,omitempty"`

	// Conditions represents the observations of the resource's current state.
	// +optional
	// +listType=map
	// +listMapKey=type
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

//+kubebuilder:object:root=true
//+kubebuilder:subresource:status
// +kubebuilder:storageversion

type OCIMachinePoolMachine struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   OCIMachinePoolMachineSpec   `json:"spec,omitempty"`
	Status OCIMachinePoolMachineStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:storageversion

// OCIMachinePoolMachineList contains a list of OCIMachinePoolMachine.
type OCIMachinePoolMachineList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []OCIMachinePoolMachine `json:"items"`
}

func init() {
	SchemeBuilder.Register(&OCIMachinePoolMachine{}, &OCIMachinePoolMachineList{})
}

// GetV1Beta2Conditions returns the standard conditions for this object.
func (c *OCIMachinePoolMachine) GetV1Beta2Conditions() []metav1.Condition {
	if c.Status.V1Beta2 == nil {
		return nil
	}
	return c.Status.V1Beta2.Conditions
}

// SetV1Beta2Conditions sets the standard conditions for this object.
func (c *OCIMachinePoolMachine) SetV1Beta2Conditions(conditions []metav1.Condition) {
	if c.Status.V1Beta2 == nil {
		c.Status.V1Beta2 = &OCIMachinePoolMachineV1Beta2Status{}
	}
	c.Status.V1Beta2.Conditions = conditions
}
