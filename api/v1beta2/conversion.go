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

package v1beta2

import (
	next "github.com/oracle/cluster-api-provider-oci/api/v1beta3"
	"sigs.k8s.io/controller-runtime/pkg/conversion"
)

// Hub keeps the identity API on its existing conversion route.
func (*OCIClusterIdentity) Hub()     {}
func (*OCIClusterIdentityList) Hub() {}

func (src *OCICluster) ConvertTo(dst conversion.Hub) error {
	return Convert_v1beta2_OCICluster_To_v1beta3_OCICluster(src, dst.(*next.OCICluster), nil)
}

func (dst *OCICluster) ConvertFrom(src conversion.Hub) error {
	return Convert_v1beta3_OCICluster_To_v1beta2_OCICluster(src.(*next.OCICluster), dst, nil)
}

func (src *OCIClusterList) ConvertTo(dst conversion.Hub) error {
	target := dst.(*next.OCIClusterList)
	target.ListMeta = src.ListMeta
	target.Items = make([]next.OCICluster, len(src.Items))
	for i := range src.Items {
		if err := src.Items[i].ConvertTo(&target.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (dst *OCIClusterList) ConvertFrom(src conversion.Hub) error {
	source := src.(*next.OCIClusterList)
	dst.ListMeta = source.ListMeta
	dst.Items = make([]OCICluster, len(source.Items))
	for i := range source.Items {
		if err := dst.Items[i].ConvertFrom(&source.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (src *OCIManagedCluster) ConvertTo(dst conversion.Hub) error {
	return Convert_v1beta2_OCIManagedCluster_To_v1beta3_OCIManagedCluster(src, dst.(*next.OCIManagedCluster), nil)
}

func (dst *OCIManagedCluster) ConvertFrom(src conversion.Hub) error {
	return Convert_v1beta3_OCIManagedCluster_To_v1beta2_OCIManagedCluster(src.(*next.OCIManagedCluster), dst, nil)
}

func (src *OCIManagedClusterList) ConvertTo(dst conversion.Hub) error {
	target := dst.(*next.OCIManagedClusterList)
	target.ListMeta = src.ListMeta
	target.Items = make([]next.OCIManagedCluster, len(src.Items))
	for i := range src.Items {
		if err := src.Items[i].ConvertTo(&target.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (dst *OCIManagedClusterList) ConvertFrom(src conversion.Hub) error {
	source := src.(*next.OCIManagedClusterList)
	dst.ListMeta = source.ListMeta
	dst.Items = make([]OCIManagedCluster, len(source.Items))
	for i := range source.Items {
		if err := dst.Items[i].ConvertFrom(&source.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (src *OCIMachine) ConvertTo(dst conversion.Hub) error {
	return Convert_v1beta2_OCIMachine_To_v1beta3_OCIMachine(src, dst.(*next.OCIMachine), nil)
}

func (dst *OCIMachine) ConvertFrom(src conversion.Hub) error {
	return Convert_v1beta3_OCIMachine_To_v1beta2_OCIMachine(src.(*next.OCIMachine), dst, nil)
}

func (src *OCIMachineList) ConvertTo(dst conversion.Hub) error {
	target := dst.(*next.OCIMachineList)
	target.ListMeta = src.ListMeta
	target.Items = make([]next.OCIMachine, len(src.Items))
	for i := range src.Items {
		if err := src.Items[i].ConvertTo(&target.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (dst *OCIMachineList) ConvertFrom(src conversion.Hub) error {
	source := src.(*next.OCIMachineList)
	dst.ListMeta = source.ListMeta
	dst.Items = make([]OCIMachine, len(source.Items))
	for i := range source.Items {
		if err := dst.Items[i].ConvertFrom(&source.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (src *OCIManagedControlPlane) ConvertTo(dst conversion.Hub) error {
	return Convert_v1beta2_OCIManagedControlPlane_To_v1beta3_OCIManagedControlPlane(src, dst.(*next.OCIManagedControlPlane), nil)
}

func (dst *OCIManagedControlPlane) ConvertFrom(src conversion.Hub) error {
	return Convert_v1beta3_OCIManagedControlPlane_To_v1beta2_OCIManagedControlPlane(src.(*next.OCIManagedControlPlane), dst, nil)
}

func (src *OCIManagedControlPlaneList) ConvertTo(dst conversion.Hub) error {
	target := dst.(*next.OCIManagedControlPlaneList)
	target.ListMeta = src.ListMeta
	target.Items = make([]next.OCIManagedControlPlane, len(src.Items))
	for i := range src.Items {
		if err := src.Items[i].ConvertTo(&target.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (dst *OCIManagedControlPlaneList) ConvertFrom(src conversion.Hub) error {
	source := src.(*next.OCIManagedControlPlaneList)
	dst.ListMeta = source.ListMeta
	dst.Items = make([]OCIManagedControlPlane, len(source.Items))
	for i := range source.Items {
		if err := dst.Items[i].ConvertFrom(&source.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (src *OCIClusterTemplate) ConvertTo(dst conversion.Hub) error {
	return Convert_v1beta2_OCIClusterTemplate_To_v1beta3_OCIClusterTemplate(src, dst.(*next.OCIClusterTemplate), nil)
}

func (dst *OCIClusterTemplate) ConvertFrom(src conversion.Hub) error {
	return Convert_v1beta3_OCIClusterTemplate_To_v1beta2_OCIClusterTemplate(src.(*next.OCIClusterTemplate), dst, nil)
}

func (src *OCIClusterTemplateList) ConvertTo(dst conversion.Hub) error {
	target := dst.(*next.OCIClusterTemplateList)
	target.ListMeta = src.ListMeta
	target.Items = make([]next.OCIClusterTemplate, len(src.Items))
	for i := range src.Items {
		if err := src.Items[i].ConvertTo(&target.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (dst *OCIClusterTemplateList) ConvertFrom(src conversion.Hub) error {
	source := src.(*next.OCIClusterTemplateList)
	dst.ListMeta = source.ListMeta
	dst.Items = make([]OCIClusterTemplate, len(source.Items))
	for i := range source.Items {
		if err := dst.Items[i].ConvertFrom(&source.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (src *OCIMachineTemplate) ConvertTo(dst conversion.Hub) error {
	return Convert_v1beta2_OCIMachineTemplate_To_v1beta3_OCIMachineTemplate(src, dst.(*next.OCIMachineTemplate), nil)
}

func (dst *OCIMachineTemplate) ConvertFrom(src conversion.Hub) error {
	return Convert_v1beta3_OCIMachineTemplate_To_v1beta2_OCIMachineTemplate(src.(*next.OCIMachineTemplate), dst, nil)
}

func (src *OCIMachineTemplateList) ConvertTo(dst conversion.Hub) error {
	target := dst.(*next.OCIMachineTemplateList)
	target.ListMeta = src.ListMeta
	target.Items = make([]next.OCIMachineTemplate, len(src.Items))
	for i := range src.Items {
		if err := src.Items[i].ConvertTo(&target.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (dst *OCIMachineTemplateList) ConvertFrom(src conversion.Hub) error {
	source := src.(*next.OCIMachineTemplateList)
	dst.ListMeta = source.ListMeta
	dst.Items = make([]OCIMachineTemplate, len(source.Items))
	for i := range source.Items {
		if err := dst.Items[i].ConvertFrom(&source.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (src *OCIManagedClusterTemplate) ConvertTo(dst conversion.Hub) error {
	return Convert_v1beta2_OCIManagedClusterTemplate_To_v1beta3_OCIManagedClusterTemplate(src, dst.(*next.OCIManagedClusterTemplate), nil)
}

func (dst *OCIManagedClusterTemplate) ConvertFrom(src conversion.Hub) error {
	return Convert_v1beta3_OCIManagedClusterTemplate_To_v1beta2_OCIManagedClusterTemplate(src.(*next.OCIManagedClusterTemplate), dst, nil)
}

func (src *OCIManagedClusterTemplateList) ConvertTo(dst conversion.Hub) error {
	target := dst.(*next.OCIManagedClusterTemplateList)
	target.ListMeta = src.ListMeta
	target.Items = make([]next.OCIManagedClusterTemplate, len(src.Items))
	for i := range src.Items {
		if err := src.Items[i].ConvertTo(&target.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (dst *OCIManagedClusterTemplateList) ConvertFrom(src conversion.Hub) error {
	source := src.(*next.OCIManagedClusterTemplateList)
	dst.ListMeta = source.ListMeta
	dst.Items = make([]OCIManagedClusterTemplate, len(source.Items))
	for i := range source.Items {
		if err := dst.Items[i].ConvertFrom(&source.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (src *OCIManagedControlPlaneTemplate) ConvertTo(dst conversion.Hub) error {
	return Convert_v1beta2_OCIManagedControlPlaneTemplate_To_v1beta3_OCIManagedControlPlaneTemplate(src, dst.(*next.OCIManagedControlPlaneTemplate), nil)
}

func (dst *OCIManagedControlPlaneTemplate) ConvertFrom(src conversion.Hub) error {
	return Convert_v1beta3_OCIManagedControlPlaneTemplate_To_v1beta2_OCIManagedControlPlaneTemplate(src.(*next.OCIManagedControlPlaneTemplate), dst, nil)
}

func (src *OCIManagedControlPlaneTemplateList) ConvertTo(dst conversion.Hub) error {
	target := dst.(*next.OCIManagedControlPlaneTemplateList)
	target.ListMeta = src.ListMeta
	target.Items = make([]next.OCIManagedControlPlaneTemplate, len(src.Items))
	for i := range src.Items {
		if err := src.Items[i].ConvertTo(&target.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (dst *OCIManagedControlPlaneTemplateList) ConvertFrom(src conversion.Hub) error {
	source := src.(*next.OCIManagedControlPlaneTemplateList)
	dst.ListMeta = source.ListMeta
	dst.Items = make([]OCIManagedControlPlaneTemplate, len(source.Items))
	for i := range source.Items {
		if err := dst.Items[i].ConvertFrom(&source.Items[i]); err != nil {
			return err
		}
	}
	return nil
}
