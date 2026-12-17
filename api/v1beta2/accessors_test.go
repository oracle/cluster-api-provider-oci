/*
 *
 * Copyright (c) 2022, Oracle and/or its affiliates.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 * /
 *
 */

package v1beta2

import (
	"reflect"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
)

func TestOCICluster_GetConditions(t *testing.T) {
	tests := []struct {
		name    string
		cluster *OCICluster
		want    clusterv1beta1.Conditions
	}{
		{
			name: "no conditions set, returns empty",
			cluster: &OCICluster{
				Status: OCIClusterStatus{
					Conditions: nil,
				},
			},
			want: nil,
		},
		{
			name: "returns existing conditions",
			cluster: &OCICluster{
				Status: OCIClusterStatus{
					Conditions: clusterv1beta1.Conditions{
						{
							Type:   clusterv1beta1.ReadyCondition,
							Status: corev1.ConditionTrue,
						},
					},
				},
			},
			want: clusterv1beta1.Conditions{
				{
					Type:   clusterv1beta1.ReadyCondition,
					Status: corev1.ConditionTrue,
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.cluster.GetConditions(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("GetConditions() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestOCICluster_SetConditions(t *testing.T) {
	tests := []struct {
		name       string
		conditions clusterv1beta1.Conditions
	}{
		{
			name: "set single condition",
			conditions: clusterv1beta1.Conditions{
				{
					Type:   "Ready",
					Status: corev1.ConditionTrue,
				},
			},
		},
		{
			name:       "set empty conditions",
			conditions: clusterv1beta1.Conditions{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &OCICluster{}
			c.SetConditions(tt.conditions)

			if !reflect.DeepEqual(c.Status.Conditions, tt.conditions) {
				t.Errorf("SetConditions() got = %v, want %v", c.Status.Conditions, tt.conditions)
			}
		})
	}
}

func TestOCICluster_GetOCIResourceIdentifier(t *testing.T) {
	tests := []struct {
		name string
		spec OCIClusterSpec
		want string
	}{
		{
			name: "with resource identifier",
			spec: OCIClusterSpec{
				OCIResourceIdentifier: "resource-123",
			},
			want: "resource-123",
		},
		{
			name: "empty resource identifier",
			spec: OCIClusterSpec{
				OCIResourceIdentifier: "",
			},
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &OCICluster{
				Spec: tt.spec,
			}
			if got := c.GetOCIResourceIdentifier(); got != tt.want {
				t.Errorf("GetOCIResourceIdentifier() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestOCIMachine_GetConditions(t *testing.T) {
	tests := []struct {
		name       string
		conditions clusterv1beta1.Conditions
	}{
		{
			name: "non-empty conditions",
			conditions: clusterv1beta1.Conditions{
				{
					Type:   "Ready",
					Status: corev1.ConditionTrue,
				},
				{
					Type:   "Provisioned",
					Status: corev1.ConditionFalse,
				},
			},
		},
		{
			name:       "empty conditions",
			conditions: clusterv1beta1.Conditions{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &OCIMachine{
				Status: OCIMachineStatus{
					Conditions: tt.conditions,
				},
			}

			if got := m.GetConditions(); !reflect.DeepEqual(got, tt.conditions) {
				t.Errorf("GetConditions() = %v, want %v", tt.conditions, tt.conditions)
			}
		})
	}
}

func TestOCIMachine_SetConditions(t *testing.T) {
	tests := []struct {
		name       string
		conditions clusterv1beta1.Conditions
	}{
		{
			name: "set non-empty conditions",
			conditions: clusterv1beta1.Conditions{
				{
					Type:   "Ready",
					Status: corev1.ConditionTrue,
				},
				{
					Type:   "Provisioned",
					Status: corev1.ConditionFalse,
				},
			},
		},
		{
			name:       "set empty conditions",
			conditions: clusterv1beta1.Conditions{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &OCIMachine{}
			m.SetConditions(tt.conditions)

			if !reflect.DeepEqual(m.Status.Conditions, tt.conditions) {
				t.Errorf("SetConditions() = %v, want %v", m.Status.Conditions, tt.conditions)
			}
		})
	}
}

func TestOCIManagedCluster_GetConditions(t *testing.T) {
	cond := clusterv1beta1.Condition{
		Type:               "Ready",
		Status:             corev1.ConditionTrue,
		LastTransitionTime: metav1.NewTime(time.Now()),
		Reason:             "TestReason",
		Message:            "TestMessage",
	}

	cluster := &OCIManagedCluster{
		Status: OCIManagedClusterStatus{
			Conditions: clusterv1beta1.Conditions{cond},
		},
	}

	got := cluster.GetConditions()
	if len(got) != 1 {
		t.Errorf("GetConditions returned wrong length, got %d, want 1", len(got))
	}
	if got[0].Type != cond.Type || got[0].Status != cond.Status || got[0].Reason != cond.Reason || got[0].Message != cond.Message {
		t.Errorf("GetConditions returned %+v, want %+v", got[0], cond)
	}
}

func TestOCIManagedCluster_SetConditions(t *testing.T) {
	cond := clusterv1beta1.Condition{
		Type:               "Ready",
		Status:             corev1.ConditionTrue,
		LastTransitionTime: metav1.NewTime(time.Now()),
		Reason:             "TestReason",
		Message:            "TestMessage",
	}

	cluster := &OCIManagedCluster{}

	cluster.SetConditions(clusterv1beta1.Conditions{cond})

	if len(cluster.Status.Conditions) != 1 {
		t.Errorf("SetConditions failed, expected 1 condition, got %d", len(cluster.Status.Conditions))
	}
	if cluster.Status.Conditions[0].Type != cond.Type || cluster.Status.Conditions[0].Status != cond.Status {
		t.Errorf("SetConditions stored wrong condition %+v, want %+v", cluster.Status.Conditions[0], cond)
	}
}

func TestOCIManagedControlPlane_GetConditions(t *testing.T) {
	want := clusterv1beta1.Conditions{
		{Type: "Ready", Status: corev1.ConditionTrue},
	}
	c := &OCIManagedControlPlane{
		Status: OCIManagedControlPlaneStatus{
			Conditions: want,
		},
	}

	got := c.GetConditions()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("GetConditions() = %v, want %v", got, want)
	}
}

func TestOCIManagedControlPlane_SetConditions(t *testing.T) {
	cond := clusterv1beta1.Conditions{
		{Type: "Updated", Status: corev1.ConditionFalse},
	}
	c := &OCIManagedControlPlane{}

	c.SetConditions(cond)
	if !reflect.DeepEqual(c.Status.Conditions, cond) {
		t.Errorf("SetConditions() failed, got %v, want %v", c.Status.Conditions, cond)
	}
}

func TestOCIManagedControlPlane_SetAddonStatus(t *testing.T) {
	version := "v1.0.0"
	state := "Installed"
	message := "Addon installed successfully"

	status := AddonStatus{
		CurrentlyInstalledVersion: &version,
		LifecycleState:            &state,
		AddonError: &AddonError{
			Message: &message,
		},
	}

	c := &OCIManagedControlPlane{}

	// Add first addon
	c.SetAddonStatus("metrics-server", status)
	got := c.Status.AddonStatus["metrics-server"]

	if got.CurrentlyInstalledVersion == nil || *got.CurrentlyInstalledVersion != version {
		t.Errorf("SetAddonStatus() CurrentlyInstalledVersion = %v, want %v", got.CurrentlyInstalledVersion, version)
	}
	if got.LifecycleState == nil || *got.LifecycleState != state {
		t.Errorf("SetAddonStatus() LifecycleState = %v, want %v", got.LifecycleState, state)
	}
	if got.AddonError == nil || got.AddonError.Message == nil || *got.AddonError.Message != message {
		t.Errorf("SetAddonStatus() AddonError.Message = %v, want %v", got.AddonError.Message, message)
	}

	// Add second addon to test map initialization and multiple entries
	secondVersion := "v2.0.0"
	secondStatus := AddonStatus{
		CurrentlyInstalledVersion: &secondVersion,
	}
	c.SetAddonStatus("logging", secondStatus)

	if len(c.Status.AddonStatus) != 2 {
		t.Errorf("Expected 2 addon statuses, got %d", len(c.Status.AddonStatus))
	}
	got2 := c.Status.AddonStatus["logging"]
	if got2.CurrentlyInstalledVersion == nil || *got2.CurrentlyInstalledVersion != secondVersion {
		t.Errorf("SetAddonStatus() second addon CurrentlyInstalledVersion = %v, want %v", got2.CurrentlyInstalledVersion, secondVersion)
	}
}
