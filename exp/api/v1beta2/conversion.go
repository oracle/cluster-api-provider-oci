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
	next "github.com/oracle/cluster-api-provider-oci/exp/api/v1beta3"
	"sigs.k8s.io/controller-runtime/pkg/conversion"
)

func (src *OCIMachinePool) ConvertTo(dst conversion.Hub) error {
	return Convert_v1beta2_OCIMachinePool_To_v1beta3_OCIMachinePool(src, dst.(*next.OCIMachinePool), nil)
}

func (dst *OCIMachinePool) ConvertFrom(src conversion.Hub) error {
	return Convert_v1beta3_OCIMachinePool_To_v1beta2_OCIMachinePool(src.(*next.OCIMachinePool), dst, nil)
}

func (src *OCIMachinePoolList) ConvertTo(dst conversion.Hub) error {
	target := dst.(*next.OCIMachinePoolList)
	target.ListMeta = src.ListMeta
	target.Items = make([]next.OCIMachinePool, len(src.Items))
	for i := range src.Items {
		if err := src.Items[i].ConvertTo(&target.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (dst *OCIMachinePoolList) ConvertFrom(src conversion.Hub) error {
	source := src.(*next.OCIMachinePoolList)
	dst.ListMeta = source.ListMeta
	dst.Items = make([]OCIMachinePool, len(source.Items))
	for i := range source.Items {
		if err := dst.Items[i].ConvertFrom(&source.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (src *OCIManagedMachinePool) ConvertTo(dst conversion.Hub) error {
	return Convert_v1beta2_OCIManagedMachinePool_To_v1beta3_OCIManagedMachinePool(src, dst.(*next.OCIManagedMachinePool), nil)
}

func (dst *OCIManagedMachinePool) ConvertFrom(src conversion.Hub) error {
	return Convert_v1beta3_OCIManagedMachinePool_To_v1beta2_OCIManagedMachinePool(src.(*next.OCIManagedMachinePool), dst, nil)
}

func (src *OCIManagedMachinePoolList) ConvertTo(dst conversion.Hub) error {
	target := dst.(*next.OCIManagedMachinePoolList)
	target.ListMeta = src.ListMeta
	target.Items = make([]next.OCIManagedMachinePool, len(src.Items))
	for i := range src.Items {
		if err := src.Items[i].ConvertTo(&target.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (dst *OCIManagedMachinePoolList) ConvertFrom(src conversion.Hub) error {
	source := src.(*next.OCIManagedMachinePoolList)
	dst.ListMeta = source.ListMeta
	dst.Items = make([]OCIManagedMachinePool, len(source.Items))
	for i := range source.Items {
		if err := dst.Items[i].ConvertFrom(&source.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (src *OCIVirtualMachinePool) ConvertTo(dst conversion.Hub) error {
	return Convert_v1beta2_OCIVirtualMachinePool_To_v1beta3_OCIVirtualMachinePool(src, dst.(*next.OCIVirtualMachinePool), nil)
}

func (dst *OCIVirtualMachinePool) ConvertFrom(src conversion.Hub) error {
	return Convert_v1beta3_OCIVirtualMachinePool_To_v1beta2_OCIVirtualMachinePool(src.(*next.OCIVirtualMachinePool), dst, nil)
}

func (src *OCIVirtualMachinePoolList) ConvertTo(dst conversion.Hub) error {
	target := dst.(*next.OCIVirtualMachinePoolList)
	target.ListMeta = src.ListMeta
	target.Items = make([]next.OCIVirtualMachinePool, len(src.Items))
	for i := range src.Items {
		if err := src.Items[i].ConvertTo(&target.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (dst *OCIVirtualMachinePoolList) ConvertFrom(src conversion.Hub) error {
	source := src.(*next.OCIVirtualMachinePoolList)
	dst.ListMeta = source.ListMeta
	dst.Items = make([]OCIVirtualMachinePool, len(source.Items))
	for i := range source.Items {
		if err := dst.Items[i].ConvertFrom(&source.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (src *OCIMachinePoolMachine) ConvertTo(dst conversion.Hub) error {
	return Convert_v1beta2_OCIMachinePoolMachine_To_v1beta3_OCIMachinePoolMachine(src, dst.(*next.OCIMachinePoolMachine), nil)
}

func (dst *OCIMachinePoolMachine) ConvertFrom(src conversion.Hub) error {
	return Convert_v1beta3_OCIMachinePoolMachine_To_v1beta2_OCIMachinePoolMachine(src.(*next.OCIMachinePoolMachine), dst, nil)
}

func (src *OCIMachinePoolMachineList) ConvertTo(dst conversion.Hub) error {
	target := dst.(*next.OCIMachinePoolMachineList)
	target.ListMeta = src.ListMeta
	target.Items = make([]next.OCIMachinePoolMachine, len(src.Items))
	for i := range src.Items {
		if err := src.Items[i].ConvertTo(&target.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (dst *OCIMachinePoolMachineList) ConvertFrom(src conversion.Hub) error {
	source := src.(*next.OCIMachinePoolMachineList)
	dst.ListMeta = source.ListMeta
	dst.Items = make([]OCIMachinePoolMachine, len(source.Items))
	for i := range source.Items {
		if err := dst.Items[i].ConvertFrom(&source.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (src *OCIManagedMachinePoolTemplate) ConvertTo(dst conversion.Hub) error {
	return Convert_v1beta2_OCIManagedMachinePoolTemplate_To_v1beta3_OCIManagedMachinePoolTemplate(src, dst.(*next.OCIManagedMachinePoolTemplate), nil)
}

func (dst *OCIManagedMachinePoolTemplate) ConvertFrom(src conversion.Hub) error {
	return Convert_v1beta3_OCIManagedMachinePoolTemplate_To_v1beta2_OCIManagedMachinePoolTemplate(src.(*next.OCIManagedMachinePoolTemplate), dst, nil)
}

func (src *OCIManagedMachinePoolTemplateList) ConvertTo(dst conversion.Hub) error {
	target := dst.(*next.OCIManagedMachinePoolTemplateList)
	target.ListMeta = src.ListMeta
	target.Items = make([]next.OCIManagedMachinePoolTemplate, len(src.Items))
	for i := range src.Items {
		if err := src.Items[i].ConvertTo(&target.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (dst *OCIManagedMachinePoolTemplateList) ConvertFrom(src conversion.Hub) error {
	source := src.(*next.OCIManagedMachinePoolTemplateList)
	dst.ListMeta = source.ListMeta
	dst.Items = make([]OCIManagedMachinePoolTemplate, len(source.Items))
	for i := range source.Items {
		if err := dst.Items[i].ConvertFrom(&source.Items[i]); err != nil {
			return err
		}
	}
	return nil
}
