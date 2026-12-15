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

package controllers

import (
	"testing"

	expinfrav1 "github.com/oracle/cluster-api-provider-oci/exp/api/v1beta3"
)

func TestCRDMigratorConfigCacheSafety(t *testing.T) {
	for obj, config := range CRDMigratorConfig(false, true) {
		if config.UseCache {
			t.Errorf("namespace-scoped migration must read all namespaces directly: %T", obj)
		}
	}
	for obj, config := range CRDMigratorConfig(true, false) {
		switch obj.(type) {
		case *expinfrav1.OCIMachinePool, *expinfrav1.OCIManagedMachinePool,
			*expinfrav1.OCIVirtualMachinePool, *expinfrav1.OCIMachinePoolMachine:
			if config.UseCache {
				t.Errorf("disabled pool controller must not need an informer for migration: %T", obj)
			}
		}
	}
}
