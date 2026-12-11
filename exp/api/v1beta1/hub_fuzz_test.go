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
	"fmt"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/randfill"
)

// Use valid metadata and current bridge objects; historical absent bridges have focused coverage.
func bridgeFuzzers() []interface{} {
	return []interface{}{
		func(obj *metav1.ObjectMeta, c randfill.Continue) {
			*obj = metav1.ObjectMeta{Name: "resource", Namespace: "default", UID: "resource-uid", Annotations: map[string]string{"ordinary": "retained"}, Labels: map[string]string{"ordinary": "retained"}}
		},
		func(obj *clusterv1beta1.ObjectMeta, c randfill.Continue) {
			c.FillNoCustom(obj)
			if len(obj.Labels) == 0 {
				obj.Labels = nil
			}
			if len(obj.Annotations) == 0 {
				obj.Annotations = nil
			}
		},
		func(obj *apiextensionsv1.JSON, c randfill.Continue) {
			obj.Raw = []byte(`{"large":9007199254740993,"nested":[true,null]}`)
		},
		func(obj *[]clusterv1.FailureDomain, c randfill.Continue) {
			c.FillNoCustom(obj)
			for i := range *obj {
				(*obj)[i].Name = fmt.Sprintf("domain-%03d", i)
			}
		},
		func(obj *clusterv1beta1.FailureDomains, c randfill.Continue) {
			c.FillNoCustom(obj)
			if value, ok := (*obj)[""]; ok {
				delete(*obj, "")
				(*obj)["valid-empty-domain"] = value
			}
		},
		func(obj *OCIMachinePoolStatus, c randfill.Continue) {
			c.FillNoCustom(obj)
			if obj.V1Beta2 == nil {
				obj.V1Beta2 = &OCIMachinePoolV1Beta2Status{}
			}
			if obj.V1Beta2.Initialization == nil {
				obj.V1Beta2.Initialization = &PoolInitializationStatus{}
			}
		},
		func(obj *OCIManagedMachinePoolStatus, c randfill.Continue) {
			c.FillNoCustom(obj)
			if obj.V1Beta2 == nil {
				obj.V1Beta2 = &OCIManagedMachinePoolV1Beta2Status{}
			}
			if obj.V1Beta2.Initialization == nil {
				obj.V1Beta2.Initialization = &PoolInitializationStatus{}
			}
		},
		func(obj *OCIVirtualMachinePoolStatus, c randfill.Continue) {
			c.FillNoCustom(obj)
			if obj.V1Beta2 == nil {
				obj.V1Beta2 = &OCIVirtualMachinePoolV1Beta2Status{}
			}
			if obj.V1Beta2.Initialization == nil {
				obj.V1Beta2.Initialization = &PoolInitializationStatus{}
			}
		},
		func(obj *OCIMachinePoolMachineStatus, c randfill.Continue) {
			c.FillNoCustom(obj)
			if obj.V1Beta2 == nil {
				obj.V1Beta2 = &OCIMachinePoolMachineV1Beta2Status{}
			}
			if obj.V1Beta2.Initialization == nil {
				obj.V1Beta2.Initialization = &PoolInitializationStatus{}
			}
		},
	}
}
