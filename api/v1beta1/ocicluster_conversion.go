/*
 Copyright (c) 2023 Oracle and/or its affiliates.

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
	"github.com/oracle/cluster-api-provider-oci/api/v1beta3"
)

func convertv1beta1NSGListTov1beta3NSGList(in []*NSG) ([]*v1beta3.NSG, error) {
	out := make([]*v1beta3.NSG, len(in))
	for i, nsg := range in {
		if nsg == nil {
			out[i] = nil
			continue
		}
		out[i] = &v1beta3.NSG{}
		err := Convert_v1beta1_NSG_To_v1beta3_NSG(nsg, out[i], nil)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func convertv1beta3NSGListTov1beta1NSGList(in []*v1beta3.NSG) ([]*NSG, error) {
	out := make([]*NSG, len(in))
	for i, nsg := range in {
		if nsg == nil {
			out[i] = nil
			continue
		}
		out[i] = &NSG{}
		err := Convert_v1beta3_NSG_To_v1beta1_NSG(nsg, out[i], nil)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func Convertv1beta1AdMapTov1beta3AdMap(in map[string]OCIAvailabilityDomain) (map[string]v1beta3.OCIAvailabilityDomain, error) {
	out := make(map[string]v1beta3.OCIAvailabilityDomain)
	for k, _ := range in {
		outV := &v1beta3.OCIAvailabilityDomain{}
		inDomain := in[k]
		err := Convert_v1beta1_OCIAvailabilityDomain_To_v1beta3_OCIAvailabilityDomain(&inDomain, outV, nil)
		if err != nil {
			return nil, err
		}
		out[k] = *outV
	}
	return out, nil
}

func Convertv1beta3AdMapTov1beta1AdMap(in map[string]v1beta3.OCIAvailabilityDomain) (map[string]OCIAvailabilityDomain, error) {
	out := make(map[string]OCIAvailabilityDomain)
	for k, _ := range in {
		outV := &OCIAvailabilityDomain{}
		inDomain := in[k]
		err := Convert_v1beta3_OCIAvailabilityDomain_To_v1beta1_OCIAvailabilityDomain(&inDomain, outV, nil)
		if err != nil {
			return nil, err
		}
		out[k] = *outV
	}
	return out, nil
}
