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

package v1beta3

// Hub marks OCICluster as the conversion hub.
func (*OCICluster) Hub() {}

// Hub marks OCIClusterList as the conversion hub.
func (*OCIClusterList) Hub() {}

// Hub marks OCIManagedCluster as the conversion hub.
func (*OCIManagedCluster) Hub() {}

// Hub marks OCIManagedClusterList as the conversion hub.
func (*OCIManagedClusterList) Hub() {}

// Hub marks OCIMachine as the conversion hub.
func (*OCIMachine) Hub() {}

// Hub marks OCIMachineList as the conversion hub.
func (*OCIMachineList) Hub() {}

// Hub marks OCIManagedControlPlane as the conversion hub.
func (*OCIManagedControlPlane) Hub() {}

// Hub marks OCIManagedControlPlaneList as the conversion hub.
func (*OCIManagedControlPlaneList) Hub() {}

// Hub marks OCIClusterTemplate as the conversion hub.
func (*OCIClusterTemplate) Hub() {}

// Hub marks OCIClusterTemplateList as the conversion hub.
func (*OCIClusterTemplateList) Hub() {}

// Hub marks OCIMachineTemplate as the conversion hub.
func (*OCIMachineTemplate) Hub() {}

// Hub marks OCIMachineTemplateList as the conversion hub.
func (*OCIMachineTemplateList) Hub() {}

// Hub marks OCIManagedClusterTemplate as the conversion hub.
func (*OCIManagedClusterTemplate) Hub() {}

// Hub marks OCIManagedClusterTemplateList as the conversion hub.
func (*OCIManagedClusterTemplateList) Hub() {}

// Hub marks OCIManagedControlPlaneTemplate as the conversion hub.
func (*OCIManagedControlPlaneTemplate) Hub() {}

// Hub marks OCIManagedControlPlaneTemplateList as the conversion hub.
func (*OCIManagedControlPlaneTemplateList) Hub() {}
