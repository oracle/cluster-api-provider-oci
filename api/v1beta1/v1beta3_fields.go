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
	v1beta3 "github.com/oracle/cluster-api-provider-oci/api/v1beta3"
	preserve "github.com/oracle/cluster-api-provider-oci/internal/conversion"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/conversion"
	utilconversion "sigs.k8s.io/cluster-api/util/conversion"
)

func Convert_v1beta1_OCIClusterStatus_To_v1beta3_OCIClusterStatus(in *OCIClusterStatus, out *v1beta3.OCIClusterStatus, s conversion.Scope) error {
	*out = v1beta3.OCIClusterStatus{}
	out.Ready = in.Ready
	out.Initialization.Provisioned = preserve.Initialization(in.Ready)
	if in.V1Beta2 != nil && in.V1Beta2.Initialization != nil {
		out.Initialization.Provisioned = preserve.CloneBool(in.V1Beta2.Initialization.Provisioned)
	}
	if in.V1Beta2 != nil {
		out.Conditions = append([]metav1.Condition{}, in.V1Beta2.Conditions...)
	}
	out.FailureDomains = preserve.FailureDomainsToList(in.FailureDomains)
	if in.Conditions != nil {
		out.Deprecated = &v1beta3.OCIClusterDeprecatedStatus{V1Beta1: &v1beta3.OCIClusterV1Beta1DeprecatedStatus{}}
		out.Deprecated.V1Beta1.Conditions = preserve.LegacyConditionsToV1Beta2(in.Conditions)
	}
	return nil
}

func Convert_v1beta3_OCIClusterStatus_To_v1beta1_OCIClusterStatus(in *v1beta3.OCIClusterStatus, out *OCIClusterStatus, s conversion.Scope) error {
	*out = OCIClusterStatus{}
	out.Ready = in.Ready
	if in.Conditions != nil {
		out.V1Beta2 = &OCIClusterV1Beta2Status{Conditions: preserve.CloneSlice(in.Conditions)}
	}
	var err error
	out.FailureDomains, err = preserve.FailureDomainsToMap(in.FailureDomains)
	if err != nil {
		return err
	}
	if in.Deprecated != nil && in.Deprecated.V1Beta1 != nil {
		out.Conditions = preserve.LegacyConditionsToV1Beta1(in.Deprecated.V1Beta1.Conditions)
	}
	if out.V1Beta2 == nil {
		out.V1Beta2 = &OCIClusterV1Beta2Status{}
	}
	out.V1Beta2.Initialization = &ResourceInitializationStatus{Provisioned: preserve.CloneBool(in.Initialization.Provisioned)}
	return nil
}

func Convert_v1beta1_OCIManagedClusterStatus_To_v1beta3_OCIManagedClusterStatus(in *OCIManagedClusterStatus, out *v1beta3.OCIManagedClusterStatus, s conversion.Scope) error {
	*out = v1beta3.OCIManagedClusterStatus{}
	out.Ready = in.Ready
	out.Initialization.Provisioned = preserve.Initialization(in.Ready)
	if in.V1Beta2 != nil && in.V1Beta2.Initialization != nil {
		out.Initialization.Provisioned = preserve.CloneBool(in.V1Beta2.Initialization.Provisioned)
	}
	if in.V1Beta2 != nil {
		out.Conditions = append([]metav1.Condition{}, in.V1Beta2.Conditions...)
	}
	out.FailureDomains = preserve.FailureDomainsToList(in.FailureDomains)
	if in.Conditions != nil {
		out.Deprecated = &v1beta3.OCIManagedClusterDeprecatedStatus{V1Beta1: &v1beta3.OCIManagedClusterV1Beta1DeprecatedStatus{}}
		out.Deprecated.V1Beta1.Conditions = preserve.LegacyConditionsToV1Beta2(in.Conditions)
	}
	return nil
}

func Convert_v1beta3_OCIManagedClusterStatus_To_v1beta1_OCIManagedClusterStatus(in *v1beta3.OCIManagedClusterStatus, out *OCIManagedClusterStatus, s conversion.Scope) error {
	*out = OCIManagedClusterStatus{}
	out.Ready = in.Ready
	if in.Conditions != nil {
		out.V1Beta2 = &OCIManagedClusterV1Beta2Status{Conditions: preserve.CloneSlice(in.Conditions)}
	}
	var err error
	out.FailureDomains, err = preserve.FailureDomainsToMap(in.FailureDomains)
	if err != nil {
		return err
	}
	if in.Deprecated != nil && in.Deprecated.V1Beta1 != nil {
		out.Conditions = preserve.LegacyConditionsToV1Beta1(in.Deprecated.V1Beta1.Conditions)
	}
	if out.V1Beta2 == nil {
		out.V1Beta2 = &OCIManagedClusterV1Beta2Status{}
	}
	out.V1Beta2.Initialization = &ResourceInitializationStatus{Provisioned: preserve.CloneBool(in.Initialization.Provisioned)}
	return nil
}

func Convert_v1beta1_OCIMachineStatus_To_v1beta3_OCIMachineStatus(in *OCIMachineStatus, out *v1beta3.OCIMachineStatus, s conversion.Scope) error {
	*out = v1beta3.OCIMachineStatus{}
	out.Ready = in.Ready
	out.Addresses = preserve.CloneSlice(in.Addresses)
	out.FailureReason = in.FailureReason
	out.FailureMessage = in.FailureMessage
	out.LaunchInstanceWorkRequestId = in.LaunchInstanceWorkRequestId
	out.CreateBackendWorkRequestId = in.CreateBackendWorkRequestId
	out.DeleteBackendWorkRequestId = in.DeleteBackendWorkRequestId
	out.Initialization.Provisioned = preserve.Initialization(in.Ready)
	if in.V1Beta2 != nil && in.V1Beta2.Initialization != nil {
		out.Initialization.Provisioned = preserve.CloneBool(in.V1Beta2.Initialization.Provisioned)
	}
	if in.V1Beta2 != nil {
		out.Conditions = append([]metav1.Condition{}, in.V1Beta2.Conditions...)
	}
	if in.Conditions != nil {
		out.Deprecated = &v1beta3.OCIMachineDeprecatedStatus{V1Beta1: &v1beta3.OCIMachineV1Beta1DeprecatedStatus{}}
		out.Deprecated.V1Beta1.Conditions = preserve.LegacyConditionsToV1Beta2(in.Conditions)
	}
	return nil
}

func Convert_v1beta3_OCIMachineStatus_To_v1beta1_OCIMachineStatus(in *v1beta3.OCIMachineStatus, out *OCIMachineStatus, s conversion.Scope) error {
	*out = OCIMachineStatus{}
	out.Ready = in.Ready
	out.Addresses = preserve.CloneSlice(in.Addresses)
	out.FailureReason = in.FailureReason
	out.FailureMessage = in.FailureMessage
	out.LaunchInstanceWorkRequestId = in.LaunchInstanceWorkRequestId
	out.CreateBackendWorkRequestId = in.CreateBackendWorkRequestId
	out.DeleteBackendWorkRequestId = in.DeleteBackendWorkRequestId
	if in.Conditions != nil {
		out.V1Beta2 = &OCIMachineV1Beta2Status{Conditions: preserve.CloneSlice(in.Conditions)}
	}
	if in.Deprecated != nil && in.Deprecated.V1Beta1 != nil {
		out.Conditions = preserve.LegacyConditionsToV1Beta1(in.Deprecated.V1Beta1.Conditions)
	}
	if out.V1Beta2 == nil {
		out.V1Beta2 = &OCIMachineV1Beta2Status{}
	}
	out.V1Beta2.Initialization = &ResourceInitializationStatus{Provisioned: preserve.CloneBool(in.Initialization.Provisioned)}
	return nil
}

func Convert_v1beta1_OCIManagedControlPlaneStatus_To_v1beta3_OCIManagedControlPlaneStatus(in *OCIManagedControlPlaneStatus, out *v1beta3.OCIManagedControlPlaneStatus, s conversion.Scope) error {
	*out = v1beta3.OCIManagedControlPlaneStatus{}
	out.Ready = in.Ready
	out.Version = in.Version
	if in.V1Beta2 != nil && in.V1Beta2.AddonStatus != nil {
		out.AddonStatus = make(map[string]v1beta3.AddonStatus, len(in.V1Beta2.AddonStatus))
		for name, value := range in.V1Beta2.AddonStatus {
			var converted v1beta3.AddonStatus
			if err := Convert_v1beta1_AddonStatus_To_v1beta3_AddonStatus(&value, &converted, s); err != nil {
				return err
			}
			out.AddonStatus[name] = converted
		}
	}
	out.Initialized = in.Initialized
	out.Initialization.ControlPlaneInitialized = preserve.Initialization(in.Initialized)
	if in.V1Beta2 != nil && in.V1Beta2.Initialization != nil {
		out.Initialization.ControlPlaneInitialized = preserve.CloneBool(in.V1Beta2.Initialization.ControlPlaneInitialized)
	}
	if in.V1Beta2 != nil {
		out.Conditions = append([]metav1.Condition{}, in.V1Beta2.Conditions...)
	}
	if in.Conditions != nil {
		out.Deprecated = &v1beta3.OCIManagedControlPlaneDeprecatedStatus{V1Beta1: &v1beta3.OCIManagedControlPlaneV1Beta1DeprecatedStatus{}}
		out.Deprecated.V1Beta1.Conditions = preserve.LegacyConditionsToV1Beta2(in.Conditions)
	}
	return nil
}

func Convert_v1beta3_OCIManagedControlPlaneStatus_To_v1beta1_OCIManagedControlPlaneStatus(in *v1beta3.OCIManagedControlPlaneStatus, out *OCIManagedControlPlaneStatus, s conversion.Scope) error {
	*out = OCIManagedControlPlaneStatus{}
	out.Ready = in.Ready
	out.Version = in.Version
	out.Initialized = in.Initialized
	if in.Conditions != nil {
		out.V1Beta2 = &OCIManagedControlPlaneV1Beta2Status{Conditions: preserve.CloneSlice(in.Conditions)}
	}
	if in.Deprecated != nil && in.Deprecated.V1Beta1 != nil {
		out.Conditions = preserve.LegacyConditionsToV1Beta1(in.Deprecated.V1Beta1.Conditions)
	}
	if out.V1Beta2 == nil {
		out.V1Beta2 = &OCIManagedControlPlaneV1Beta2Status{}
	}
	out.V1Beta2.Initialization = &ControlPlaneInitializationStatus{ControlPlaneInitialized: preserve.CloneBool(in.Initialization.ControlPlaneInitialized)}
	if in.AddonStatus != nil {
		out.V1Beta2.AddonStatus = make(map[string]AddonStatus, len(in.AddonStatus))
		for name, value := range in.AddonStatus {
			var converted AddonStatus
			if err := Convert_v1beta3_AddonStatus_To_v1beta1_AddonStatus(&value, &converted, s); err != nil {
				return err
			}
			out.V1Beta2.AddonStatus[name] = converted
		}
	}
	return nil
}

func Convert_v1beta1_OCICluster_To_v1beta3_OCICluster(in *OCICluster, out *v1beta3.OCICluster, s conversion.Scope) error {
	if err := autoConvert_v1beta1_OCICluster_To_v1beta3_OCICluster(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	ad, err := Convertv1beta1AdMapTov1beta3AdMap(in.Status.AvailabilityDomains)
	if err != nil {
		return err
	}
	out.Spec.AvailabilityDomains = ad
	var restored preserve.ClusterSnapshot[v1beta3.OCIClusterSpec, v1beta3.OCIClusterDeprecatedStatus]
	if ok, err := utilconversion.UnmarshalData(out, &restored); err != nil || !ok {
		return err
	}
	if restored.Status.Deprecated != nil {
		if out.Status.Deprecated == nil {
			out.Status.Deprecated = &v1beta3.OCIClusterDeprecatedStatus{}
		}
		if restored.Status.Deprecated.V1Beta1 != nil && out.Status.Deprecated.V1Beta1 == nil {
			out.Status.Deprecated.V1Beta1 = &v1beta3.OCIClusterV1Beta1DeprecatedStatus{}
		}
	}
	restored.Status.FailureDomains.RestoreControlPlane(out.Status.FailureDomains)
	out.Spec.NetworkSpec.Vcn.NetworkSecurityGroup.Skip = restored.Spec.NetworkSpec.Vcn.NetworkSecurityGroup.Skip
	out.Spec.NetworkSpec.Vcn.NATGateway.Skip = restored.Spec.NetworkSpec.Vcn.NATGateway.Skip
	out.Spec.NetworkSpec.Vcn.ServiceGateway.Skip = restored.Spec.NetworkSpec.Vcn.ServiceGateway.Skip
	out.Spec.NetworkSpec.Vcn.InternetGateway.Skip = restored.Spec.NetworkSpec.Vcn.InternetGateway.Skip
	out.Spec.NetworkSpec.Vcn.RouteTable.Skip = restored.Spec.NetworkSpec.Vcn.RouteTable.Skip
	out.Spec.NetworkSpec.APIServerLB.LoadBalancerType = restored.Spec.NetworkSpec.APIServerLB.LoadBalancerType
	out.Spec.ClientOverrides = restored.Spec.ClientOverrides
	return nil
}

func Convert_v1beta3_OCICluster_To_v1beta1_OCICluster(in *v1beta3.OCICluster, out *OCICluster, s conversion.Scope) error {
	if err := autoConvert_v1beta3_OCICluster_To_v1beta1_OCICluster(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	ad, err := Convertv1beta3AdMapTov1beta1AdMap(in.Spec.AvailabilityDomains)
	if err != nil {
		return err
	}
	out.Status.AvailabilityDomains = ad
	keepDeprecated := in.Status.Deprecated != nil && len(out.Status.Conditions) == 0
	status := preserve.StatusSnapshot(keepDeprecated, keepDeprecated && in.Status.Deprecated.V1Beta1 != nil, in.Status.FailureDomains)
	spec := clusterSpecSnapshot(&in.Spec.NetworkSpec, "clientOverrides", in.Spec.ClientOverrides)
	return preserve.MarshalSnapshot(out, spec, status)
}

func Convert_v1beta1_OCIManagedCluster_To_v1beta3_OCIManagedCluster(in *OCIManagedCluster, out *v1beta3.OCIManagedCluster, s conversion.Scope) error {
	if err := autoConvert_v1beta1_OCIManagedCluster_To_v1beta3_OCIManagedCluster(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	ad, err := Convertv1beta1AdMapTov1beta3AdMap(in.Status.AvailabilityDomains)
	if err != nil {
		return err
	}
	out.Spec.AvailabilityDomains = ad
	var restored preserve.ClusterSnapshot[v1beta3.OCIManagedClusterSpec, v1beta3.OCIManagedClusterDeprecatedStatus]
	if ok, err := utilconversion.UnmarshalData(out, &restored); err != nil || !ok {
		return err
	}
	if restored.Status.Deprecated != nil {
		if out.Status.Deprecated == nil {
			out.Status.Deprecated = &v1beta3.OCIManagedClusterDeprecatedStatus{}
		}
		if restored.Status.Deprecated.V1Beta1 != nil && out.Status.Deprecated.V1Beta1 == nil {
			out.Status.Deprecated.V1Beta1 = &v1beta3.OCIManagedClusterV1Beta1DeprecatedStatus{}
		}
	}
	restored.Status.FailureDomains.RestoreControlPlane(out.Status.FailureDomains)
	out.Spec.NetworkSpec.Vcn.NetworkSecurityGroup.Skip = restored.Spec.NetworkSpec.Vcn.NetworkSecurityGroup.Skip
	out.Spec.NetworkSpec.Vcn.NATGateway.Skip = restored.Spec.NetworkSpec.Vcn.NATGateway.Skip
	out.Spec.NetworkSpec.Vcn.ServiceGateway.Skip = restored.Spec.NetworkSpec.Vcn.ServiceGateway.Skip
	out.Spec.NetworkSpec.Vcn.InternetGateway.Skip = restored.Spec.NetworkSpec.Vcn.InternetGateway.Skip
	out.Spec.NetworkSpec.Vcn.RouteTable.Skip = restored.Spec.NetworkSpec.Vcn.RouteTable.Skip
	out.Spec.NetworkSpec.APIServerLB.LoadBalancerType = restored.Spec.NetworkSpec.APIServerLB.LoadBalancerType
	out.Spec.ClientOverrides = restored.Spec.ClientOverrides
	return nil
}

func Convert_v1beta3_OCIManagedCluster_To_v1beta1_OCIManagedCluster(in *v1beta3.OCIManagedCluster, out *OCIManagedCluster, s conversion.Scope) error {
	if err := autoConvert_v1beta3_OCIManagedCluster_To_v1beta1_OCIManagedCluster(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	ad, err := Convertv1beta3AdMapTov1beta1AdMap(in.Spec.AvailabilityDomains)
	if err != nil {
		return err
	}
	out.Status.AvailabilityDomains = ad
	keepDeprecated := in.Status.Deprecated != nil && len(out.Status.Conditions) == 0
	status := preserve.StatusSnapshot(keepDeprecated, keepDeprecated && in.Status.Deprecated.V1Beta1 != nil, in.Status.FailureDomains)
	spec := clusterSpecSnapshot(&in.Spec.NetworkSpec, "hostUrl", in.Spec.ClientOverrides)
	return preserve.MarshalSnapshot(out, spec, status)
}

func Convert_v1beta1_OCIMachine_To_v1beta3_OCIMachine(in *OCIMachine, out *v1beta3.OCIMachine, s conversion.Scope) error {
	if err := autoConvert_v1beta1_OCIMachine_To_v1beta3_OCIMachine(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	var restored v1beta3.OCIMachine
	if ok, err := utilconversion.UnmarshalData(out, &restored); err != nil || !ok {
		return err
	}
	if restored.Status.Deprecated != nil {
		if out.Status.Deprecated == nil {
			out.Status.Deprecated = &v1beta3.OCIMachineDeprecatedStatus{}
		}
		if restored.Status.Deprecated.V1Beta1 != nil && out.Status.Deprecated.V1Beta1 == nil {
			out.Status.Deprecated.V1Beta1 = &v1beta3.OCIMachineV1Beta1DeprecatedStatus{}
		}
	}
	return nil
}

func Convert_v1beta3_OCIMachine_To_v1beta1_OCIMachine(in *v1beta3.OCIMachine, out *OCIMachine, s conversion.Scope) error {
	if err := autoConvert_v1beta3_OCIMachine_To_v1beta1_OCIMachine(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	keepDeprecated := in.Status.Deprecated != nil && len(out.Status.Conditions) == 0
	status := preserve.StatusSnapshot(keepDeprecated, keepDeprecated && in.Status.Deprecated.V1Beta1 != nil, nil)
	return preserve.MarshalSnapshot(out, nil, status)
}

func Convert_v1beta1_OCIManagedControlPlane_To_v1beta3_OCIManagedControlPlane(in *OCIManagedControlPlane, out *v1beta3.OCIManagedControlPlane, s conversion.Scope) error {
	if err := autoConvert_v1beta1_OCIManagedControlPlane_To_v1beta3_OCIManagedControlPlane(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	var restored v1beta3.OCIManagedControlPlane
	if ok, err := utilconversion.UnmarshalData(out, &restored); err != nil || !ok {
		return err
	}
	if restored.Status.Deprecated != nil {
		if out.Status.Deprecated == nil {
			out.Status.Deprecated = &v1beta3.OCIManagedControlPlaneDeprecatedStatus{}
		}
		if restored.Status.Deprecated.V1Beta1 != nil && out.Status.Deprecated.V1Beta1 == nil {
			out.Status.Deprecated.V1Beta1 = &v1beta3.OCIManagedControlPlaneV1Beta1DeprecatedStatus{}
		}
	}
	out.Spec.ClusterType = restored.Spec.ClusterType
	out.Spec.Addons = restored.Spec.Addons
	out.Spec.ClusterOption.OpenIdConnectDiscovery = restored.Spec.ClusterOption.OpenIdConnectDiscovery
	out.Spec.ClusterOption.OpenIdConnectTokenAuthenticationConfig = restored.Spec.ClusterOption.OpenIdConnectTokenAuthenticationConfig
	// A legacy status writer can omit the typed map. Explicit replacements win.
	if out.Status.AddonStatus == nil {
		out.Status.AddonStatus = restored.Status.AddonStatus
	}
	return nil
}

func Convert_v1beta3_OCIManagedControlPlane_To_v1beta1_OCIManagedControlPlane(in *v1beta3.OCIManagedControlPlane, out *OCIManagedControlPlane, s conversion.Scope) error {
	if err := autoConvert_v1beta3_OCIManagedControlPlane_To_v1beta1_OCIManagedControlPlane(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	// A persisted control plane with no observations must project {}. On
	// ordinary updates Kubernetes carries that typed status into conversion.
	if out.Status.V1Beta2.AddonStatus == nil {
		out.Status.V1Beta2.AddonStatus = map[string]AddonStatus{}
	}
	keepDeprecated := in.Status.Deprecated != nil && len(out.Status.Conditions) == 0
	status := preserve.StatusSnapshot(keepDeprecated, keepDeprecated && in.Status.Deprecated.V1Beta1 != nil, nil)
	spec := map[string]any{}
	if in.Spec.ClusterType != "" {
		spec["clusterType"] = in.Spec.ClusterType
	}
	if len(in.Spec.Addons) > 0 {
		spec["addons"] = in.Spec.Addons
	}
	options := map[string]any{}
	if v := in.Spec.ClusterOption.OpenIdConnectDiscovery; v != nil {
		options["openIdConnectDiscovery"] = v
	}
	if v := in.Spec.ClusterOption.OpenIdConnectTokenAuthenticationConfig; v != nil {
		options["openIdConnectTokenAuthenticationConfig"] = v
	}
	if len(options) > 0 {
		spec["clusterOptions"] = options
	}
	// Pre-bridge v1 status writers can omit this otherwise typed field.
	if len(in.Status.AddonStatus) > 0 {
		status["addonStatus"] = in.Status.AddonStatus
	}
	return preserve.MarshalSnapshot(out, spec, status)
}

func Convert_v1beta1_OCIClusterTemplate_To_v1beta3_OCIClusterTemplate(in *OCIClusterTemplate, out *v1beta3.OCIClusterTemplate, s conversion.Scope) error {
	if err := autoConvert_v1beta1_OCIClusterTemplate_To_v1beta3_OCIClusterTemplate(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	var restored v1beta3.OCIClusterTemplate
	if ok, err := utilconversion.UnmarshalData(out, &restored); err != nil || !ok {
		return err
	}
	out.Spec.Template.Spec.NetworkSpec.Vcn.NetworkSecurityGroup.Skip = restored.Spec.Template.Spec.NetworkSpec.Vcn.NetworkSecurityGroup.Skip
	out.Spec.Template.Spec.NetworkSpec.Vcn.NATGateway.Skip = restored.Spec.Template.Spec.NetworkSpec.Vcn.NATGateway.Skip
	out.Spec.Template.Spec.NetworkSpec.Vcn.ServiceGateway.Skip = restored.Spec.Template.Spec.NetworkSpec.Vcn.ServiceGateway.Skip
	out.Spec.Template.Spec.NetworkSpec.Vcn.InternetGateway.Skip = restored.Spec.Template.Spec.NetworkSpec.Vcn.InternetGateway.Skip
	out.Spec.Template.Spec.NetworkSpec.Vcn.RouteTable.Skip = restored.Spec.Template.Spec.NetworkSpec.Vcn.RouteTable.Skip
	out.Spec.Template.Spec.NetworkSpec.APIServerLB.LoadBalancerType = restored.Spec.Template.Spec.NetworkSpec.APIServerLB.LoadBalancerType
	out.Spec.Template.Spec.ClientOverrides = restored.Spec.Template.Spec.ClientOverrides
	out.Spec.Template.Spec.AvailabilityDomains = restored.Spec.Template.Spec.AvailabilityDomains
	return nil
}

func Convert_v1beta3_OCIClusterTemplate_To_v1beta1_OCIClusterTemplate(in *v1beta3.OCIClusterTemplate, out *OCIClusterTemplate, s conversion.Scope) error {
	if err := autoConvert_v1beta3_OCIClusterTemplate_To_v1beta1_OCIClusterTemplate(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	template := &in.Spec.Template.Spec
	fields := clusterSpecSnapshot(&template.NetworkSpec, "clientOverrides", template.ClientOverrides)
	if len(template.AvailabilityDomains) > 0 {
		fields["availabilityDomains"] = template.AvailabilityDomains
	}
	var spec map[string]any
	if len(fields) > 0 {
		spec = map[string]any{"template": map[string]any{"spec": fields}}
	}
	return preserve.MarshalSnapshot(out, spec, nil)
}

func Convert_v1beta1_OCIMachineTemplate_To_v1beta3_OCIMachineTemplate(in *OCIMachineTemplate, out *v1beta3.OCIMachineTemplate, s conversion.Scope) error {
	if err := autoConvert_v1beta1_OCIMachineTemplate_To_v1beta3_OCIMachineTemplate(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	delete(out.Annotations, utilconversion.DataAnnotation)
	return preserve.ValidateAnnotations(out)
}

func Convert_v1beta3_OCIMachineTemplate_To_v1beta1_OCIMachineTemplate(in *v1beta3.OCIMachineTemplate, out *OCIMachineTemplate, s conversion.Scope) error {
	if err := autoConvert_v1beta3_OCIMachineTemplate_To_v1beta1_OCIMachineTemplate(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	delete(out.Annotations, utilconversion.DataAnnotation)
	return preserve.ValidateAnnotations(out)
}

func Convert_v1beta1_OCIManagedClusterTemplate_To_v1beta3_OCIManagedClusterTemplate(in *OCIManagedClusterTemplate, out *v1beta3.OCIManagedClusterTemplate, s conversion.Scope) error {
	if err := autoConvert_v1beta1_OCIManagedClusterTemplate_To_v1beta3_OCIManagedClusterTemplate(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	delete(out.Annotations, utilconversion.DataAnnotation)
	return preserve.ValidateAnnotations(out)
}

func Convert_v1beta3_OCIManagedClusterTemplate_To_v1beta1_OCIManagedClusterTemplate(in *v1beta3.OCIManagedClusterTemplate, out *OCIManagedClusterTemplate, s conversion.Scope) error {
	if err := autoConvert_v1beta3_OCIManagedClusterTemplate_To_v1beta1_OCIManagedClusterTemplate(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	delete(out.Annotations, utilconversion.DataAnnotation)
	return preserve.ValidateAnnotations(out)
}

func Convert_v1beta1_OCIManagedControlPlaneTemplate_To_v1beta3_OCIManagedControlPlaneTemplate(in *OCIManagedControlPlaneTemplate, out *v1beta3.OCIManagedControlPlaneTemplate, s conversion.Scope) error {
	if err := autoConvert_v1beta1_OCIManagedControlPlaneTemplate_To_v1beta3_OCIManagedControlPlaneTemplate(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	delete(out.Annotations, utilconversion.DataAnnotation)
	return preserve.ValidateAnnotations(out)
}

func Convert_v1beta3_OCIManagedControlPlaneTemplate_To_v1beta1_OCIManagedControlPlaneTemplate(in *v1beta3.OCIManagedControlPlaneTemplate, out *OCIManagedControlPlaneTemplate, s conversion.Scope) error {
	if err := autoConvert_v1beta3_OCIManagedControlPlaneTemplate_To_v1beta1_OCIManagedControlPlaneTemplate(in, out, s); err != nil {
		return err
	}
	out.ObjectMeta = *in.ObjectMeta.DeepCopy()
	delete(out.Annotations, utilconversion.DataAnnotation)
	return preserve.ValidateAnnotations(out)
}

// clusterSpecSnapshot keeps only the network settings and overrides absent from v1.
func clusterSpecSnapshot(network *v1beta3.NetworkSpec, overridesKey string, overrides *v1beta3.ClientOverrides) map[string]any {
	spec := map[string]any{}
	vcn := map[string]any{}
	for key, skip := range map[string]bool{
		"networkSecurityGroup": network.Vcn.NetworkSecurityGroup.Skip,
		"natGateway":           network.Vcn.NATGateway.Skip,
		"serviceGateway":       network.Vcn.ServiceGateway.Skip,
		"internetGateway":      network.Vcn.InternetGateway.Skip,
		"routeTable":           network.Vcn.RouteTable.Skip,
	} {
		if skip {
			vcn[key] = map[string]bool{"skip": true}
		}
	}
	net := map[string]any{}
	if len(vcn) > 0 {
		net["vcn"] = vcn
	}
	if lb := network.APIServerLB.LoadBalancerType; lb != "" {
		net["apiServerLoadBalancer"] = map[string]any{"loadBalancerType": lb}
	}
	if len(net) > 0 {
		spec["networkSpec"] = net
	}
	if overrides != nil {
		spec[overridesKey] = overrides
	}
	return spec
}
