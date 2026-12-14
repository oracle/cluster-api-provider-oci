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

package conversion

import (
	"encoding/json"
	"fmt"
	"sort"

	legacy "sigs.k8s.io/cluster-api/api/core/v1beta1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
)

// FailureDomainsToList copies named legacy domains in stable order.
// An empty legacy key cannot identify a domain in the native API.
func FailureDomainsToList(in legacy.FailureDomains) []clusterv1.FailureDomain {
	if in == nil {
		return nil
	}
	names := make([]string, 0, len(in))
	for name := range in {
		if name != "" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	out := make([]clusterv1.FailureDomain, 0, len(in))
	for _, name := range names {
		value := in[name]
		controlPlane := value.ControlPlane
		out = append(out, clusterv1.FailureDomain{Name: name, ControlPlane: &controlPlane, Attributes: CloneMap(value.Attributes)})
	}
	return out
}

// FailureDomainsToMap rejects duplicate names that a map cannot represent.
func FailureDomainsToMap(in []clusterv1.FailureDomain) (legacy.FailureDomains, error) {
	if in == nil {
		return nil, nil
	}
	out := make(legacy.FailureDomains, len(in))
	for _, domain := range in {
		if _, exists := out[domain.Name]; exists {
			return nil, fmt.Errorf("duplicate failure domain name %q", domain.Name)
		}
		controlPlane := domain.ControlPlane != nil && *domain.ControlPlane
		out[domain.Name] = legacy.FailureDomainSpec{ControlPlane: controlPlane, Attributes: CloneMap(domain.Attributes)}
	}
	return out, nil
}

// SnapshotDomains reads the list used by the hub. A map has no optional
// controlPlane values to restore; its current values come from typed status.
type SnapshotDomains []clusterv1.FailureDomain

func (d *SnapshotDomains) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '{' {
		*d = nil
		return nil
	}
	return json.Unmarshal(data, (*[]clusterv1.FailureDomain)(d))
}

// ClusterSnapshot reads the hub spec and the two status details a spoke cannot represent.
type ClusterSnapshot[Spec, Deprecated any] struct {
	Spec   Spec `json:"spec"`
	Status struct {
		Deprecated     *Deprecated     `json:"deprecated"`
		FailureDomains SnapshotDomains `json:"failureDomains"`
		Initialization struct {
			Provisioned *bool `json:"provisioned"`
		} `json:"initialization"`
	} `json:"status"`
}

// RestoreControlPlane keeps an unset hub value when a spoke returns its zero value.
func (saved SnapshotDomains) RestoreControlPlane(domains []clusterv1.FailureDomain) {
	if len(saved) == 0 {
		return
	}
	unset := make(map[string]bool, len(saved))
	for _, domain := range saved {
		if domain.ControlPlane == nil {
			unset[domain.Name] = true
		}
	}
	for i := range domains {
		domain := &domains[i]
		if unset[domain.Name] && domain.ControlPlane != nil && !*domain.ControlPlane {
			domain.ControlPlane = nil
		}
	}
}
