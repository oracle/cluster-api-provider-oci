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
	infrav1 "github.com/oracle/cluster-api-provider-oci/api/v1beta3"
	expinfrav1 "github.com/oracle/cluster-api-provider-oci/exp/api/v1beta3"
	"sigs.k8s.io/cluster-api/controllers/crdmigrator"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// CRDMigratorConfig registers the resources moving to v1beta3 storage.
// Disable cached migration reads when the manager watches a single namespace:
// a CRD's storedVersions describes objects across all namespaces.
// Pool informers are only available when the MachinePool feature is enabled.
// Keep these RBAC markers and config/rbac/role.yaml aligned with the registered CRDs.
// +kubebuilder:rbac:groups=apiextensions.k8s.io,resources=customresourcedefinitions;customresourcedefinitions/status,verbs=patch;update,resourceNames=ociclusters.infrastructure.cluster.x-k8s.io;ociclustertemplates.infrastructure.cluster.x-k8s.io;ocimachines.infrastructure.cluster.x-k8s.io;ocimachinetemplates.infrastructure.cluster.x-k8s.io;ocimanagedclusters.infrastructure.cluster.x-k8s.io;ocimanagedclustertemplates.infrastructure.cluster.x-k8s.io;ocimanagedcontrolplanes.infrastructure.cluster.x-k8s.io;ocimanagedcontrolplanetemplates.infrastructure.cluster.x-k8s.io;ocimachinepools.infrastructure.cluster.x-k8s.io;ocimachinepoolmachines.infrastructure.cluster.x-k8s.io;ocimanagedmachinepools.infrastructure.cluster.x-k8s.io;ocimanagedmachinepooltemplates.infrastructure.cluster.x-k8s.io;ocivirtualmachinepools.infrastructure.cluster.x-k8s.io
// +kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=ociclustertemplates;ocimachinetemplates;ocimanagedclustertemplates;ocimanagedcontrolplanetemplates;ocimanagedmachinepooltemplates,verbs=get;list;watch;patch;update
func CRDMigratorConfig(useCache, machinePoolsEnabled bool) map[client.Object]crdmigrator.ByObjectConfig {
	status := crdmigrator.ByObjectConfig{UseCache: useCache, UseStatusForStorageVersionMigration: true}
	poolStatus := crdmigrator.ByObjectConfig{UseCache: useCache && machinePoolsEnabled, UseStatusForStorageVersionMigration: true}
	return map[client.Object]crdmigrator.ByObjectConfig{
		&infrav1.OCICluster{}:                       status,
		&infrav1.OCIMachine{}:                       status,
		&infrav1.OCIManagedCluster{}:                status,
		&infrav1.OCIManagedControlPlane{}:           status,
		&infrav1.OCIClusterTemplate{}:               {},
		&infrav1.OCIMachineTemplate{}:               {},
		&infrav1.OCIManagedClusterTemplate{}:        {},
		&infrav1.OCIManagedControlPlaneTemplate{}:   {},
		&expinfrav1.OCIMachinePool{}:                poolStatus,
		&expinfrav1.OCIManagedMachinePool{}:         poolStatus,
		&expinfrav1.OCIVirtualMachinePool{}:         poolStatus,
		&expinfrav1.OCIMachinePoolMachine{}:         poolStatus,
		&expinfrav1.OCIManagedMachinePoolTemplate{}: {},
	}
}
