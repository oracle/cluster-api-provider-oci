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

import legacy "sigs.k8s.io/cluster-api/api/core/v1beta2"

// GetV1Beta1Conditions returns the legacy conditions exposed through retained APIs.
func (obj *OCICluster) GetV1Beta1Conditions() legacy.Conditions {
	if obj.Status.Deprecated == nil || obj.Status.Deprecated.V1Beta1 == nil {
		return nil
	}
	return obj.Status.Deprecated.V1Beta1.Conditions
}

// SetV1Beta1Conditions preserves legacy conditions alongside standard conditions.
func (obj *OCICluster) SetV1Beta1Conditions(conditions legacy.Conditions) {
	if obj.Status.Deprecated == nil {
		obj.Status.Deprecated = &OCIClusterDeprecatedStatus{}
	}
	if obj.Status.Deprecated.V1Beta1 == nil {
		obj.Status.Deprecated.V1Beta1 = &OCIClusterV1Beta1DeprecatedStatus{}
	}
	obj.Status.Deprecated.V1Beta1.Conditions = conditions
}

// GetV1Beta1Conditions returns the legacy conditions exposed through retained APIs.
func (obj *OCIManagedCluster) GetV1Beta1Conditions() legacy.Conditions {
	if obj.Status.Deprecated == nil || obj.Status.Deprecated.V1Beta1 == nil {
		return nil
	}
	return obj.Status.Deprecated.V1Beta1.Conditions
}

// SetV1Beta1Conditions preserves legacy conditions alongside standard conditions.
func (obj *OCIManagedCluster) SetV1Beta1Conditions(conditions legacy.Conditions) {
	if obj.Status.Deprecated == nil {
		obj.Status.Deprecated = &OCIManagedClusterDeprecatedStatus{}
	}
	if obj.Status.Deprecated.V1Beta1 == nil {
		obj.Status.Deprecated.V1Beta1 = &OCIManagedClusterV1Beta1DeprecatedStatus{}
	}
	obj.Status.Deprecated.V1Beta1.Conditions = conditions
}

// GetV1Beta1Conditions returns the legacy conditions exposed through retained APIs.
func (obj *OCIMachine) GetV1Beta1Conditions() legacy.Conditions {
	if obj.Status.Deprecated == nil || obj.Status.Deprecated.V1Beta1 == nil {
		return nil
	}
	return obj.Status.Deprecated.V1Beta1.Conditions
}

// SetV1Beta1Conditions preserves legacy conditions alongside standard conditions.
func (obj *OCIMachine) SetV1Beta1Conditions(conditions legacy.Conditions) {
	if obj.Status.Deprecated == nil {
		obj.Status.Deprecated = &OCIMachineDeprecatedStatus{}
	}
	if obj.Status.Deprecated.V1Beta1 == nil {
		obj.Status.Deprecated.V1Beta1 = &OCIMachineV1Beta1DeprecatedStatus{}
	}
	obj.Status.Deprecated.V1Beta1.Conditions = conditions
}

// GetV1Beta1Conditions returns the legacy conditions exposed through retained APIs.
func (obj *OCIManagedControlPlane) GetV1Beta1Conditions() legacy.Conditions {
	if obj.Status.Deprecated == nil || obj.Status.Deprecated.V1Beta1 == nil {
		return nil
	}
	return obj.Status.Deprecated.V1Beta1.Conditions
}

// SetV1Beta1Conditions preserves legacy conditions alongside standard conditions.
func (obj *OCIManagedControlPlane) SetV1Beta1Conditions(conditions legacy.Conditions) {
	if obj.Status.Deprecated == nil {
		obj.Status.Deprecated = &OCIManagedControlPlaneDeprecatedStatus{}
	}
	if obj.Status.Deprecated.V1Beta1 == nil {
		obj.Status.Deprecated.V1Beta1 = &OCIManagedControlPlaneV1Beta1DeprecatedStatus{}
	}
	obj.Status.Deprecated.V1Beta1.Conditions = conditions
}
