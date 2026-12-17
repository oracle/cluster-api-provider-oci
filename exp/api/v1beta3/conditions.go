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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	legacy "sigs.k8s.io/cluster-api/api/core/v1beta2"
)

// GetV1Beta1Conditions returns the legacy conditions exposed through retained APIs.
func (obj *OCIMachinePool) GetV1Beta1Conditions() legacy.Conditions {
	if obj.Status.Deprecated == nil || obj.Status.Deprecated.V1Beta1 == nil {
		return nil
	}
	return obj.Status.Deprecated.V1Beta1.Conditions
}

// SetV1Beta1Conditions preserves legacy conditions alongside standard conditions.
func (obj *OCIMachinePool) SetV1Beta1Conditions(conditions legacy.Conditions) {
	if obj.Status.Deprecated == nil {
		obj.Status.Deprecated = &OCIMachinePoolDeprecatedStatus{}
	}
	if obj.Status.Deprecated.V1Beta1 == nil {
		obj.Status.Deprecated.V1Beta1 = &OCIMachinePoolV1Beta1DeprecatedStatus{}
	}
	obj.Status.Deprecated.V1Beta1.Conditions = conditions
}

// GetV1Beta1Conditions returns the legacy conditions exposed through retained APIs.
func (obj *OCIManagedMachinePool) GetV1Beta1Conditions() legacy.Conditions {
	if obj.Status.Deprecated == nil || obj.Status.Deprecated.V1Beta1 == nil {
		return nil
	}
	return obj.Status.Deprecated.V1Beta1.Conditions
}

// SetV1Beta1Conditions preserves legacy conditions alongside standard conditions.
func (obj *OCIManagedMachinePool) SetV1Beta1Conditions(conditions legacy.Conditions) {
	if obj.Status.Deprecated == nil {
		obj.Status.Deprecated = &OCIManagedMachinePoolDeprecatedStatus{}
	}
	if obj.Status.Deprecated.V1Beta1 == nil {
		obj.Status.Deprecated.V1Beta1 = &OCIManagedMachinePoolV1Beta1DeprecatedStatus{}
	}
	obj.Status.Deprecated.V1Beta1.Conditions = conditions
}

// GetV1Beta1Conditions returns the legacy conditions exposed through retained APIs.
func (obj *OCIVirtualMachinePool) GetV1Beta1Conditions() legacy.Conditions {
	if obj.Status.Deprecated == nil || obj.Status.Deprecated.V1Beta1 == nil {
		return nil
	}
	return obj.Status.Deprecated.V1Beta1.Conditions
}

// SetV1Beta1Conditions preserves legacy conditions alongside standard conditions.
func (obj *OCIVirtualMachinePool) SetV1Beta1Conditions(conditions legacy.Conditions) {
	if obj.Status.Deprecated == nil {
		obj.Status.Deprecated = &OCIVirtualMachinePoolDeprecatedStatus{}
	}
	if obj.Status.Deprecated.V1Beta1 == nil {
		obj.Status.Deprecated.V1Beta1 = &OCIVirtualMachinePoolV1Beta1DeprecatedStatus{}
	}
	obj.Status.Deprecated.V1Beta1.Conditions = conditions
}

// GetV1Beta1Conditions returns the legacy conditions exposed through retained APIs.
func (obj *OCIMachinePoolMachine) GetV1Beta1Conditions() legacy.Conditions {
	if obj.Status.Deprecated == nil || obj.Status.Deprecated.V1Beta1 == nil {
		return nil
	}
	return obj.Status.Deprecated.V1Beta1.Conditions
}

// SetV1Beta1Conditions preserves legacy conditions alongside standard conditions.
func (obj *OCIMachinePoolMachine) SetV1Beta1Conditions(conditions legacy.Conditions) {
	if obj.Status.Deprecated == nil {
		obj.Status.Deprecated = &OCIMachinePoolMachineDeprecatedStatus{}
	}
	if obj.Status.Deprecated.V1Beta1 == nil {
		obj.Status.Deprecated.V1Beta1 = &OCIMachinePoolMachineV1Beta1DeprecatedStatus{}
	}
	obj.Status.Deprecated.V1Beta1.Conditions = conditions
}

// GetConditions returns standard conditions for the member infrastructure object.
func (obj *OCIMachinePoolMachine) GetConditions() []metav1.Condition { return obj.Status.Conditions }

// SetConditions sets standard conditions for the member infrastructure object.
func (obj *OCIMachinePoolMachine) SetConditions(conditions []metav1.Condition) {
	obj.Status.Conditions = conditions
}
