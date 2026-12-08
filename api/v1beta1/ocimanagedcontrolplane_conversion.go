/*
Copyright (c) 2021, 2022 Oracle and/or its affiliates.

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

package v1beta1

import (
	"github.com/oracle/cluster-api-provider-oci/api/v1beta2"
	utilconversion "sigs.k8s.io/cluster-api/util/conversion"
	"sigs.k8s.io/controller-runtime/pkg/conversion"
)

// ConvertTo converts the v1beta1 OCIManagedCluster receiver to a v1beta2 OCIManagedCluster.
func (src *OCIManagedControlPlane) ConvertTo(dstRaw conversion.Hub) error {
	dst := dstRaw.(*v1beta2.OCIManagedControlPlane)
	if err := Convert_v1beta1_OCIManagedControlPlane_To_v1beta2_OCIManagedControlPlane(src, dst, nil); err != nil {
		return err
	}

	restored := &v1beta2.OCIManagedControlPlane{}
	if ok, err := utilconversion.UnmarshalData(src, restored); err != nil || !ok {
		return err
	}
	dst.Spec.ClusterType = restored.Spec.ClusterType
	dst.Spec.Addons = restored.Spec.Addons
	dst.Status.AddonStatus = restored.Status.AddonStatus

	// Handle ClusterOption conversion
	// Copy OpenIdConnectDiscovery if present
	if restored.Spec.ClusterOption.OpenIdConnectDiscovery != nil {
		if dst.Spec.ClusterOption.OpenIdConnectDiscovery == nil {
			dst.Spec.ClusterOption.OpenIdConnectDiscovery = &v1beta2.OpenIDConnectDiscovery{}
		}
		dst.Spec.ClusterOption.OpenIdConnectDiscovery.IsOpenIdConnectDiscoveryEnabled =
			restored.Spec.ClusterOption.OpenIdConnectDiscovery.IsOpenIdConnectDiscoveryEnabled
	}

	// Copy OpenIdConnectTokenAuthenticationConfig if present
	if restored.Spec.ClusterOption.OpenIdConnectTokenAuthenticationConfig != nil {
		if dst.Spec.ClusterOption.OpenIdConnectTokenAuthenticationConfig == nil {
			dst.Spec.ClusterOption.OpenIdConnectTokenAuthenticationConfig = &v1beta2.OpenIDConnectTokenAuthenticationConfig{}
		}
		*dst.Spec.ClusterOption.OpenIdConnectTokenAuthenticationConfig =
			*restored.Spec.ClusterOption.OpenIdConnectTokenAuthenticationConfig
	}

	return nil
}

// ConvertFrom converts receiver to a v1beta2 OCIManagedControlPlane.
func (r *OCIManagedControlPlane) ConvertFrom(srcRaw conversion.Hub) error {
	src := srcRaw.(*v1beta2.OCIManagedControlPlane)

	if err := Convert_v1beta2_OCIManagedControlPlane_To_v1beta1_OCIManagedControlPlane(src, r, nil); err != nil {
		return err
	}

	// The spoke already carries the bridge conditions in status.
	snapshot := *src
	snapshot.Status.V1Beta2 = nil
	if err := utilconversion.MarshalData(&snapshot, r); err != nil {
		return err
	}

	return nil
}
