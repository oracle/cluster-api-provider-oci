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

// Hub marks OCIMachinePool as the conversion hub.
func (*OCIMachinePool) Hub() {}

// Hub marks OCIMachinePoolList as the conversion hub.
func (*OCIMachinePoolList) Hub() {}

// Hub marks OCIManagedMachinePool as the conversion hub.
func (*OCIManagedMachinePool) Hub() {}

// Hub marks OCIManagedMachinePoolList as the conversion hub.
func (*OCIManagedMachinePoolList) Hub() {}

// Hub marks OCIVirtualMachinePool as the conversion hub.
func (*OCIVirtualMachinePool) Hub() {}

// Hub marks OCIVirtualMachinePoolList as the conversion hub.
func (*OCIVirtualMachinePoolList) Hub() {}

// Hub marks OCIMachinePoolMachine as the conversion hub.
func (*OCIMachinePoolMachine) Hub() {}

// Hub marks OCIMachinePoolMachineList as the conversion hub.
func (*OCIMachinePoolMachineList) Hub() {}

// Hub marks OCIManagedMachinePoolTemplate as the conversion hub.
func (*OCIManagedMachinePoolTemplate) Hub() {}

// Hub marks OCIManagedMachinePoolTemplateList as the conversion hub.
func (*OCIManagedMachinePoolTemplateList) Hub() {}
