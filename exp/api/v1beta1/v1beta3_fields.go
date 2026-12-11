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

import (
	v1beta3 "github.com/oracle/cluster-api-provider-oci/exp/api/v1beta3"
	preserve "github.com/oracle/cluster-api-provider-oci/internal/conversion"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/conversion"
	capierrors "sigs.k8s.io/cluster-api/api/deprecated/errors"
	utilconversion "sigs.k8s.io/cluster-api/util/conversion"
)

func Convert_v1beta1_OCIMachinePoolStatus_To_v1beta3_OCIMachinePoolStatus(in *OCIMachinePoolStatus, out *v1beta3.OCIMachinePoolStatus, s conversion.Scope) error {
	*out = v1beta3.OCIMachinePoolStatus{}
	out.Ready = in.Ready
	out.Replicas = in.Replicas
	out.InfrastructureMachineKind = in.InfrastructureMachineKind
	out.Initialization.Provisioned = preserve.Initialization(in.Ready)
	if in.V1Beta2 != nil && in.V1Beta2.Initialization != nil {
		out.Initialization.Provisioned = preserve.CloneBool(in.V1Beta2.Initialization.Provisioned)
	}
	if in.V1Beta2 != nil {
		out.Conditions = append([]metav1.Condition{}, in.V1Beta2.Conditions...)
	}
	if in.Conditions != nil || in.FailureReason != nil || in.FailureMessage != nil {
		out.Deprecated = &v1beta3.OCIMachinePoolDeprecatedStatus{V1Beta1: &v1beta3.OCIMachinePoolV1Beta1DeprecatedStatus{}}
		out.Deprecated.V1Beta1.Conditions = preserve.LegacyConditionsToV1Beta2(in.Conditions)
		out.Deprecated.V1Beta1.FailureReason = in.FailureReason
		out.Deprecated.V1Beta1.FailureMessage = in.FailureMessage
	}
	return nil
}

func Convert_v1beta3_OCIMachinePoolStatus_To_v1beta1_OCIMachinePoolStatus(in *v1beta3.OCIMachinePoolStatus, out *OCIMachinePoolStatus, s conversion.Scope) error {
	*out = OCIMachinePoolStatus{}
	out.Ready = in.Ready
	out.Replicas = in.Replicas
	out.InfrastructureMachineKind = in.InfrastructureMachineKind
	if in.Conditions != nil {
		out.V1Beta2 = &OCIMachinePoolV1Beta2Status{Conditions: preserve.CloneSlice(in.Conditions)}
	}
	if in.Deprecated != nil && in.Deprecated.V1Beta1 != nil {
		out.Conditions = preserve.LegacyConditionsToV1Beta1(in.Deprecated.V1Beta1.Conditions)
		out.FailureReason = in.Deprecated.V1Beta1.FailureReason
		out.FailureMessage = in.Deprecated.V1Beta1.FailureMessage
	}
	if out.V1Beta2 == nil {
		out.V1Beta2 = &OCIMachinePoolV1Beta2Status{}
	}
	out.V1Beta2.Initialization = &PoolInitializationStatus{Provisioned: preserve.CloneBool(in.Initialization.Provisioned)}
	return nil
}

func Convert_v1beta1_OCIManagedMachinePoolStatus_To_v1beta3_OCIManagedMachinePoolStatus(in *OCIManagedMachinePoolStatus, out *v1beta3.OCIManagedMachinePoolStatus, s conversion.Scope) error {
	*out = v1beta3.OCIManagedMachinePoolStatus{}
	out.Ready = in.Ready
	out.NodepoolLifecycleState = in.NodepoolLifecycleState
	out.Replicas = in.Replicas
	out.InfrastructureMachineKind = in.InfrastructureMachineKind
	out.Initialization.Provisioned = preserve.Initialization(in.Ready)
	if in.V1Beta2 != nil && in.V1Beta2.Initialization != nil {
		out.Initialization.Provisioned = preserve.CloneBool(in.V1Beta2.Initialization.Provisioned)
	}
	if in.V1Beta2 != nil {
		out.Conditions = append([]metav1.Condition{}, in.V1Beta2.Conditions...)
	}
	if in.Conditions != nil || in.FailureReason != nil || in.FailureMessages != nil {
		out.Deprecated = &v1beta3.OCIManagedMachinePoolDeprecatedStatus{V1Beta1: &v1beta3.OCIManagedMachinePoolV1Beta1DeprecatedStatus{}}
		out.Deprecated.V1Beta1.Conditions = preserve.LegacyConditionsToV1Beta2(in.Conditions)
		out.Deprecated.V1Beta1.FailureReason = (*string)(in.FailureReason)
		out.Deprecated.V1Beta1.FailureMessages = preserve.CloneSlice(in.FailureMessages)
	}
	return nil
}

func Convert_v1beta3_OCIManagedMachinePoolStatus_To_v1beta1_OCIManagedMachinePoolStatus(in *v1beta3.OCIManagedMachinePoolStatus, out *OCIManagedMachinePoolStatus, s conversion.Scope) error {
	*out = OCIManagedMachinePoolStatus{}
	out.Ready = in.Ready
	out.NodepoolLifecycleState = in.NodepoolLifecycleState
	out.Replicas = in.Replicas
	out.InfrastructureMachineKind = in.InfrastructureMachineKind
	if in.Conditions != nil {
		out.V1Beta2 = &OCIManagedMachinePoolV1Beta2Status{Conditions: preserve.CloneSlice(in.Conditions)}
	}
	if in.Deprecated != nil && in.Deprecated.V1Beta1 != nil {
		out.Conditions = preserve.LegacyConditionsToV1Beta1(in.Deprecated.V1Beta1.Conditions)
		out.FailureReason = (*capierrors.MachineStatusError)(in.Deprecated.V1Beta1.FailureReason)
		out.FailureMessages = preserve.CloneSlice(in.Deprecated.V1Beta1.FailureMessages)
	}
	if out.V1Beta2 == nil {
		out.V1Beta2 = &OCIManagedMachinePoolV1Beta2Status{}
	}
	out.V1Beta2.Initialization = &PoolInitializationStatus{Provisioned: preserve.CloneBool(in.Initialization.Provisioned)}
	return nil
}

func Convert_v1beta1_OCIVirtualMachinePoolStatus_To_v1beta3_OCIVirtualMachinePoolStatus(in *OCIVirtualMachinePoolStatus, out *v1beta3.OCIVirtualMachinePoolStatus, s conversion.Scope) error {
	*out = v1beta3.OCIVirtualMachinePoolStatus{}
	out.Ready = in.Ready
	out.Replicas = in.Replicas
	out.NodepoolLifecycleState = in.NodepoolLifecycleState
	out.InfrastructureMachineKind = in.InfrastructureMachineKind
	out.Initialization.Provisioned = preserve.Initialization(in.Ready)
	if in.V1Beta2 != nil && in.V1Beta2.Initialization != nil {
		out.Initialization.Provisioned = preserve.CloneBool(in.V1Beta2.Initialization.Provisioned)
	}
	if in.V1Beta2 != nil {
		out.Conditions = append([]metav1.Condition{}, in.V1Beta2.Conditions...)
	}
	if in.Conditions != nil || in.FailureReason != nil || in.FailureMessages != nil {
		out.Deprecated = &v1beta3.OCIVirtualMachinePoolDeprecatedStatus{V1Beta1: &v1beta3.OCIVirtualMachinePoolV1Beta1DeprecatedStatus{}}
		out.Deprecated.V1Beta1.Conditions = preserve.LegacyConditionsToV1Beta2(in.Conditions)
		out.Deprecated.V1Beta1.FailureReason = in.FailureReason
		out.Deprecated.V1Beta1.FailureMessages = preserve.CloneSlice(in.FailureMessages)
	}
	return nil
}

func Convert_v1beta3_OCIVirtualMachinePoolStatus_To_v1beta1_OCIVirtualMachinePoolStatus(in *v1beta3.OCIVirtualMachinePoolStatus, out *OCIVirtualMachinePoolStatus, s conversion.Scope) error {
	*out = OCIVirtualMachinePoolStatus{}
	out.Ready = in.Ready
	out.Replicas = in.Replicas
	out.NodepoolLifecycleState = in.NodepoolLifecycleState
	out.InfrastructureMachineKind = in.InfrastructureMachineKind
	if in.Conditions != nil {
		out.V1Beta2 = &OCIVirtualMachinePoolV1Beta2Status{Conditions: preserve.CloneSlice(in.Conditions)}
	}
	if in.Deprecated != nil && in.Deprecated.V1Beta1 != nil {
		out.Conditions = preserve.LegacyConditionsToV1Beta1(in.Deprecated.V1Beta1.Conditions)
		out.FailureReason = in.Deprecated.V1Beta1.FailureReason
		out.FailureMessages = preserve.CloneSlice(in.Deprecated.V1Beta1.FailureMessages)
	}
	if out.V1Beta2 == nil {
		out.V1Beta2 = &OCIVirtualMachinePoolV1Beta2Status{}
	}
	out.V1Beta2.Initialization = &PoolInitializationStatus{Provisioned: preserve.CloneBool(in.Initialization.Provisioned)}
	return nil
}

func Convert_v1beta1_OCIMachinePoolMachineStatus_To_v1beta3_OCIMachinePoolMachineStatus(in *OCIMachinePoolMachineStatus, out *v1beta3.OCIMachinePoolMachineStatus, s conversion.Scope) error {
	*out = v1beta3.OCIMachinePoolMachineStatus{}
	out.Ready = in.Ready
	out.Initialization.Provisioned = preserve.Initialization(in.Ready)
	if in.V1Beta2 != nil && in.V1Beta2.Initialization != nil {
		out.Initialization.Provisioned = preserve.CloneBool(in.V1Beta2.Initialization.Provisioned)
	}
	if in.V1Beta2 != nil {
		out.Conditions = append([]metav1.Condition{}, in.V1Beta2.Conditions...)
	}
	if in.Conditions != nil {
		out.Deprecated = &v1beta3.OCIMachinePoolMachineDeprecatedStatus{V1Beta1: &v1beta3.OCIMachinePoolMachineV1Beta1DeprecatedStatus{}}
		out.Deprecated.V1Beta1.Conditions = preserve.LegacyConditionsToV1Beta2(in.Conditions)
	}
	return nil
}

func Convert_v1beta3_OCIMachinePoolMachineStatus_To_v1beta1_OCIMachinePoolMachineStatus(in *v1beta3.OCIMachinePoolMachineStatus, out *OCIMachinePoolMachineStatus, s conversion.Scope) error {
	*out = OCIMachinePoolMachineStatus{}
	out.Ready = in.Ready
	if in.Conditions != nil {
		out.V1Beta2 = &OCIMachinePoolMachineV1Beta2Status{Conditions: preserve.CloneSlice(in.Conditions)}
	}
	if in.Deprecated != nil && in.Deprecated.V1Beta1 != nil {
		out.Conditions = preserve.LegacyConditionsToV1Beta1(in.Deprecated.V1Beta1.Conditions)
	}
	if out.V1Beta2 == nil {
		out.V1Beta2 = &OCIMachinePoolMachineV1Beta2Status{}
	}
	out.V1Beta2.Initialization = &PoolInitializationStatus{Provisioned: preserve.CloneBool(in.Initialization.Provisioned)}
	return nil
}

func Convert_v1beta1_OCIMachinePool_To_v1beta3_OCIMachinePool(in *OCIMachinePool, out *v1beta3.OCIMachinePool, s conversion.Scope) error {
	if err := autoConvert_v1beta1_OCIMachinePool_To_v1beta3_OCIMachinePool(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	var restored v1beta3.OCIMachinePool
	if ok, err := utilconversion.UnmarshalData(out, &restored); err != nil || !ok {
		return err
	}
	if restored.Status.Deprecated != nil {
		if out.Status.Deprecated == nil {
			out.Status.Deprecated = &v1beta3.OCIMachinePoolDeprecatedStatus{}
		}
		if restored.Status.Deprecated.V1Beta1 != nil && out.Status.Deprecated.V1Beta1 == nil {
			out.Status.Deprecated.V1Beta1 = &v1beta3.OCIMachinePoolV1Beta1DeprecatedStatus{}
		}
	}
	return nil
}

func Convert_v1beta3_OCIMachinePool_To_v1beta1_OCIMachinePool(in *v1beta3.OCIMachinePool, out *OCIMachinePool, s conversion.Scope) error {
	if err := autoConvert_v1beta3_OCIMachinePool_To_v1beta1_OCIMachinePool(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	keepDeprecated := in.Status.Deprecated != nil && len(out.Status.Conditions) == 0 && out.Status.FailureReason == nil && out.Status.FailureMessage == nil
	status := preserve.StatusSnapshot(keepDeprecated, keepDeprecated && in.Status.Deprecated.V1Beta1 != nil, nil)
	return preserve.MarshalSnapshot(out, nil, status)
}

func Convert_v1beta1_OCIManagedMachinePool_To_v1beta3_OCIManagedMachinePool(in *OCIManagedMachinePool, out *v1beta3.OCIManagedMachinePool, s conversion.Scope) error {
	if err := autoConvert_v1beta1_OCIManagedMachinePool_To_v1beta3_OCIManagedMachinePool(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	var restored v1beta3.OCIManagedMachinePool
	if ok, err := utilconversion.UnmarshalData(out, &restored); err != nil || !ok {
		return err
	}
	if restored.Status.Deprecated != nil {
		if out.Status.Deprecated == nil {
			out.Status.Deprecated = &v1beta3.OCIManagedMachinePoolDeprecatedStatus{}
		}
		if restored.Status.Deprecated.V1Beta1 != nil && out.Status.Deprecated.V1Beta1 == nil {
			out.Status.Deprecated.V1Beta1 = &v1beta3.OCIManagedMachinePoolV1Beta1DeprecatedStatus{}
		}
	}
	out.Spec.NodePoolCyclingDetails = restored.Spec.NodePoolCyclingDetails
	return nil
}

func Convert_v1beta3_OCIManagedMachinePool_To_v1beta1_OCIManagedMachinePool(in *v1beta3.OCIManagedMachinePool, out *OCIManagedMachinePool, s conversion.Scope) error {
	if err := autoConvert_v1beta3_OCIManagedMachinePool_To_v1beta1_OCIManagedMachinePool(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	keepDeprecated := in.Status.Deprecated != nil && len(out.Status.Conditions) == 0 && out.Status.FailureReason == nil && len(out.Status.FailureMessages) == 0
	status := preserve.StatusSnapshot(keepDeprecated, keepDeprecated && in.Status.Deprecated.V1Beta1 != nil, nil)
	var spec map[string]any
	if in.Spec.NodePoolCyclingDetails != nil {
		spec = map[string]any{"nodePoolCyclingDetails": in.Spec.NodePoolCyclingDetails}
	}
	return preserve.MarshalSnapshot(out, spec, status)
}

func Convert_v1beta1_OCIVirtualMachinePool_To_v1beta3_OCIVirtualMachinePool(in *OCIVirtualMachinePool, out *v1beta3.OCIVirtualMachinePool, s conversion.Scope) error {
	if err := autoConvert_v1beta1_OCIVirtualMachinePool_To_v1beta3_OCIVirtualMachinePool(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	var restored v1beta3.OCIVirtualMachinePool
	if ok, err := utilconversion.UnmarshalData(out, &restored); err != nil || !ok {
		return err
	}
	if restored.Status.Deprecated != nil {
		if out.Status.Deprecated == nil {
			out.Status.Deprecated = &v1beta3.OCIVirtualMachinePoolDeprecatedStatus{}
		}
		if restored.Status.Deprecated.V1Beta1 != nil && out.Status.Deprecated.V1Beta1 == nil {
			out.Status.Deprecated.V1Beta1 = &v1beta3.OCIVirtualMachinePoolV1Beta1DeprecatedStatus{}
		}
	}
	return nil
}

func Convert_v1beta3_OCIVirtualMachinePool_To_v1beta1_OCIVirtualMachinePool(in *v1beta3.OCIVirtualMachinePool, out *OCIVirtualMachinePool, s conversion.Scope) error {
	if err := autoConvert_v1beta3_OCIVirtualMachinePool_To_v1beta1_OCIVirtualMachinePool(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	keepDeprecated := in.Status.Deprecated != nil && len(out.Status.Conditions) == 0 && out.Status.FailureReason == nil && len(out.Status.FailureMessages) == 0
	status := preserve.StatusSnapshot(keepDeprecated, keepDeprecated && in.Status.Deprecated.V1Beta1 != nil, nil)
	return preserve.MarshalSnapshot(out, nil, status)
}

func Convert_v1beta1_OCIMachinePoolMachine_To_v1beta3_OCIMachinePoolMachine(in *OCIMachinePoolMachine, out *v1beta3.OCIMachinePoolMachine, s conversion.Scope) error {
	if err := autoConvert_v1beta1_OCIMachinePoolMachine_To_v1beta3_OCIMachinePoolMachine(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	var restored v1beta3.OCIMachinePoolMachine
	if ok, err := utilconversion.UnmarshalData(out, &restored); err != nil || !ok {
		return err
	}
	if restored.Status.Deprecated != nil {
		if out.Status.Deprecated == nil {
			out.Status.Deprecated = &v1beta3.OCIMachinePoolMachineDeprecatedStatus{}
		}
		if restored.Status.Deprecated.V1Beta1 != nil && out.Status.Deprecated.V1Beta1 == nil {
			out.Status.Deprecated.V1Beta1 = &v1beta3.OCIMachinePoolMachineV1Beta1DeprecatedStatus{}
		}
	}
	return nil
}

func Convert_v1beta3_OCIMachinePoolMachine_To_v1beta1_OCIMachinePoolMachine(in *v1beta3.OCIMachinePoolMachine, out *OCIMachinePoolMachine, s conversion.Scope) error {
	if err := autoConvert_v1beta3_OCIMachinePoolMachine_To_v1beta1_OCIMachinePoolMachine(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	keepDeprecated := in.Status.Deprecated != nil && len(out.Status.Conditions) == 0
	status := preserve.StatusSnapshot(keepDeprecated, keepDeprecated && in.Status.Deprecated.V1Beta1 != nil, nil)
	return preserve.MarshalSnapshot(out, nil, status)
}

func Convert_v1beta1_OCIManagedMachinePoolTemplate_To_v1beta3_OCIManagedMachinePoolTemplate(in *OCIManagedMachinePoolTemplate, out *v1beta3.OCIManagedMachinePoolTemplate, s conversion.Scope) error {
	if err := autoConvert_v1beta1_OCIManagedMachinePoolTemplate_To_v1beta3_OCIManagedMachinePoolTemplate(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	delete(out.Annotations, utilconversion.DataAnnotation)
	return preserve.ValidateAnnotations(out)
}

func Convert_v1beta3_OCIManagedMachinePoolTemplate_To_v1beta1_OCIManagedMachinePoolTemplate(in *v1beta3.OCIManagedMachinePoolTemplate, out *OCIManagedMachinePoolTemplate, s conversion.Scope) error {
	if err := autoConvert_v1beta3_OCIManagedMachinePoolTemplate_To_v1beta1_OCIManagedMachinePoolTemplate(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	delete(out.Annotations, utilconversion.DataAnnotation)
	return preserve.ValidateAnnotations(out)
}
