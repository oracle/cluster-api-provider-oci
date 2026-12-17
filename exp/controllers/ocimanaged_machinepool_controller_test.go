/*
 Copyright (c) 2021, 2022 Oracle and/or its affiliates.

 Licensed under the Apache License, Version 2.0 (the "License");
 you may not use this file except in compliance with the License.
 You may obtain a copy of the License at

      https://www.apache.org/licenses/LICENSE-2.0

 Unless required by applicable law or agreed to in writing, software
 distributed under the License is distributed on an "AS IS" BASIS,
 WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 See the License for the specific language governing permissions and
import (
*/

package controllers

import (
	"context"
	"errors"
	"testing"

	"github.com/golang/mock/gomock"
	. "github.com/onsi/gomega"
	infrastructurev1beta3 "github.com/oracle/cluster-api-provider-oci/api/v1beta3"
	"github.com/oracle/cluster-api-provider-oci/cloud/ociutil"
	"github.com/oracle/cluster-api-provider-oci/cloud/scope"
	"github.com/oracle/cluster-api-provider-oci/cloud/services/containerengine/mock_containerengine"
	infrav3exp "github.com/oracle/cluster-api-provider-oci/exp/api/v1beta3"
	"github.com/oracle/oci-go-sdk/v65/common"
	oke "github.com/oracle/oci-go-sdk/v65/containerengine"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/util/conditions"
	v1beta1conditions "sigs.k8s.io/cluster-api/util/conditions/deprecated/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

func TestManagedMachinePoolReconciliation(t *testing.T) {
	var (
		r        OCIManagedMachinePoolReconciler
		mockCtrl *gomock.Controller
		req      reconcile.Request
		recorder *record.FakeRecorder
	)

	setup := func(t *testing.T, g *WithT) {
		mockCtrl = gomock.NewController(t)
		recorder = record.NewFakeRecorder(2)
	}
	teardown := func(t *testing.T, g *WithT) {
		mockCtrl.Finish()
	}
	tests := []struct {
		name             string
		errorExpected    bool
		objects          []client.Object
		expectedEvent    string
		eventNotExpected string
	}{
		{
			name:          "machine pool does not exist",
			errorExpected: false,
			objects:       []client.Object{getSecret()},
		},
		{
			name:          "no owner reference",
			errorExpected: false,
			objects:       []client.Object{getSecret(), getOCIManagedMachinePoolWithNoOwner()},
			expectedEvent: "OwnerRefNotSet",
		},
		{
			name:          "cluster does not exist",
			errorExpected: false,
			objects:       []client.Object{getSecret(), getOCIManagedMachinePool(), getMachinePool()},
			expectedEvent: "ClusterDoesNotExist",
		},
		{
			name:             "paused cluster",
			errorExpected:    false,
			objects:          []client.Object{getSecret(), getOCIManagedMachinePool(), getMachinePool(), getPausedCluster()},
			eventNotExpected: "ClusterDoesNotExist",
		},
		{
			name:          "ocimanagedcluster does not exist",
			errorExpected: false,
			objects:       []client.Object{getSecret(), getOCIManagedMachinePool(), getMachinePool(), getCluster()},
			expectedEvent: "ClusterNotAvailable",
		},
	}

	clientProvider, err := scope.MockNewClientProvider(scope.MockOCIClients{})
	if err != nil {
		t.Error(err)
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			defer teardown(t, g)
			setup(t, g)

			client := fake.NewClientBuilder().WithStatusSubresource(&infrav3exp.OCIMachinePoolMachine{}).WithScheme(testScheme()).WithObjects(tc.objects...).WithStatusSubresource(tc.objects...).Build()
			r = OCIManagedMachinePoolReconciler{
				Client:         client,
				Scheme:         testScheme(),
				Recorder:       recorder,
				ClientProvider: clientProvider,
				Region:         MockTestRegion,
			}
			req = reconcile.Request{
				NamespacedName: types.NamespacedName{
					Namespace: "test",
					Name:      "test",
				},
			}

			_, err := r.Reconcile(context.Background(), req)
			if tc.errorExpected {
				g.Expect(err).To(Not(BeNil()))
			} else {
				g.Expect(err).To(BeNil())
			}
			if tc.expectedEvent != "" {
				g.Eventually(recorder.Events).Should(Receive(ContainSubstring(tc.expectedEvent)))
			}
			if tc.eventNotExpected != "" {
				g.Eventually(recorder.Events).ShouldNot(Receive(ContainSubstring(tc.eventNotExpected)))
			}
		})
	}
}

func TestNormalReconciliationFunction(t *testing.T) {
	var (
		r                     OCIManagedMachinePoolReconciler
		mockCtrl              *gomock.Controller
		recorder              *record.FakeRecorder
		ociManagedMachinePool *infrav3exp.OCIManagedMachinePool
		okeClient             *mock_containerengine.MockClient
		ms                    *scope.ManagedMachinePoolScope
		k8sClient             client.WithWatch
	)

	tags := make(map[string]string)
	tags[ociutil.CreatedBy] = ociutil.OCIClusterAPIProvider
	tags[ociutil.ClusterResourceIdentifier] = "resource_uid"

	setup := func(t *testing.T, g *WithT) {
		var err error
		mockCtrl = gomock.NewController(t)
		k8sClient = interceptor.NewClient(fake.NewClientBuilder().WithStatusSubresource(&infrav3exp.OCIMachinePoolMachine{}).WithScheme(testScheme()).WithObjects(getSecret()).Build(), interceptor.Funcs{})
		okeClient = mock_containerengine.NewMockClient(mockCtrl)
		machinePool := getMachinePool()
		ociManagedMachinePool = getOCIManagedMachinePool()
		ociCluster := getOCIManagedClusterWithOwner()
		ociManagedControlPlane := infrastructurev1beta3.OCIManagedControlPlane{
			Spec: infrastructurev1beta3.OCIManagedControlPlaneSpec{
				ID: common.String("cluster-id"),
			},
			Status: infrastructurev1beta3.OCIManagedControlPlaneStatus{
				Initialization: infrastructurev1beta3.OCIManagedControlPlaneInitializationStatus{ControlPlaneInitialized: common.Bool(true)},
			},
		}
		ms, err = scope.NewManagedMachinePoolScope(scope.ManagedMachinePoolScopeParams{
			ContainerEngineClient:  okeClient,
			OCIManagedCluster:      ociCluster,
			Cluster:                getCluster(),
			Client:                 k8sClient,
			OCIManagedMachinePool:  ociManagedMachinePool,
			MachinePool:            machinePool,
			OCIManagedControlPlane: &ociManagedControlPlane,
		})

		recorder = record.NewFakeRecorder(2)
		r = OCIManagedMachinePoolReconciler{
			Client:   k8sClient,
			Scheme:   testScheme(),
			Recorder: recorder,
		}
		g.Expect(err).To(BeNil())
	}
	teardown := func(t *testing.T, g *WithT) {
		mockCtrl.Finish()
	}
	type test struct {
		name                    string
		errorExpected           bool
		expectedEvent           string
		eventNotExpected        string
		conditionAssertion      []conditionAssertion
		testSpecificSetup       func(t *test, machinePoolScope *scope.ManagedMachinePoolScope, okeClient *mock_containerengine.MockClient)
		validate                func(g *WithT, t *test)
		expectedFailureMessages []string
		expectedError           string
		createPoolMachines      []infrav3exp.OCIMachinePoolMachine
		deletePoolMachines      []clusterv1.Machine
	}
	waitingTest := func(name string, infrastructureProvisioned, controlPlaneReady bool) test {
		return test{
			name: name,
			testSpecificSetup: func(_ *test, poolScope *scope.ManagedMachinePoolScope, _ *mock_containerengine.MockClient) {
				poolScope.Cluster.Status.Initialization.InfrastructureProvisioned = common.Bool(infrastructureProvisioned)
				poolScope.OCIManagedControlPlane.Status.Initialization.ControlPlaneInitialized = common.Bool(controlPlaneReady)
				pool := poolScope.OCIManagedMachinePool
				pool.Status.Ready = true
				v1beta1conditions.MarkTrue(pool, infrav3exp.NodePoolReadyCondition)
				conditions.Set(pool, metav1.Condition{
					Type:   string(infrav3exp.NodePoolReadyCondition),
					Status: metav1.ConditionTrue,
					Reason: clusterv1.ReadyReason,
				})
			},
			validate: func(g *WithT, _ *test) {
				g.Expect(ociManagedMachinePool.Status.Ready).To(BeTrue())
				g.Expect(v1beta1conditions.IsTrue(ociManagedMachinePool, infrav3exp.NodePoolReadyCondition)).To(BeTrue())
				g.Expect(conditions.IsTrue(ociManagedMachinePool, string(infrav3exp.NodePoolReadyCondition))).To(BeTrue())
			},
		}
	}
	tests := []test{
		waitingTest("preserves readiness while waiting for infrastructure", false, true),
		waitingTest("preserves readiness while waiting for control plane", true, false),
		{
			name:               "node pool in creating state",
			errorExpected:      false,
			conditionAssertion: []conditionAssertion{{infrav3exp.NodePoolReadyCondition, corev1.ConditionFalse, clusterv1.ConditionSeverityInfo, infrav3exp.NodePoolNotReadyReason}},
			testSpecificSetup: func(t *test, machinePoolScope *scope.ManagedMachinePoolScope, okeClient *mock_containerengine.MockClient) {
				t.createPoolMachines = make([]infrav3exp.OCIMachinePoolMachine, 0)
				r.Client = interceptor.NewClient(fake.NewClientBuilder().WithStatusSubresource(&infrav3exp.OCIMachinePoolMachine{}).WithObjects(getSecret()).Build(), interceptor.Funcs{
					Create: func(ctx context.Context, client client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
						m := obj.(*infrav3exp.OCIMachinePoolMachine)
						t.createPoolMachines = append(t.createPoolMachines, *m)
						return client.Create(ctx, obj, opts...)
					},
				})
				okeClient.EXPECT().GetNodePool(gomock.Any(), gomock.Eq(oke.GetNodePoolRequest{
					NodePoolId: common.String("test"),
				})).
					Return(oke.GetNodePoolResponse{
						NodePool: oke.NodePool{
							Id:             common.String("test"),
							LifecycleState: oke.NodePoolLifecycleStateCreating,
							FreeformTags:   tags,
							Nodes: []oke.Node{{
								Id:             common.String("id-1"),
								Name:           common.String("name-1"),
								LifecycleState: oke.NodeLifecycleStateCreating,
							}},
						},
					}, nil)
			},
			validate: func(g *WithT, t *test) {
				g.Expect(len(t.createPoolMachines)).To(Equal(1))
				machine := t.createPoolMachines[0]
				g.Expect(machine.Spec.MachineType).To(Equal(infrav3exp.Managed))
				g.Expect(*machine.Spec.InstanceName).To(Equal("name-1"))
				g.Expect(*machine.Spec.ProviderID).To(Equal("id-1"))
				g.Expect(*machine.Spec.OCID).To(Equal("id-1"))
			},
		},
		{
			name:               "delete unwanted machinepool machine",
			errorExpected:      false,
			conditionAssertion: []conditionAssertion{{infrav3exp.NodePoolReadyCondition, corev1.ConditionFalse, clusterv1.ConditionSeverityInfo, infrav3exp.NodePoolNotReadyReason}},
			testSpecificSetup: func(t *test, machinePoolScope *scope.ManagedMachinePoolScope, okeClient *mock_containerengine.MockClient) {
				t.createPoolMachines = make([]infrav3exp.OCIMachinePoolMachine, 0)
				fakeClient := fake.NewClientBuilder().WithStatusSubresource(&infrav3exp.OCIMachinePoolMachine{}).WithScheme(testScheme()).WithObjects(&infrav3exp.OCIMachinePoolMachine{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "test",
						Namespace: "test",
						Labels: map[string]string{
							clusterv1.ClusterNameLabel:     "test-cluster",
							clusterv1.MachinePoolNameLabel: "test",
						},
						OwnerReferences: []metav1.OwnerReference{
							{
								Kind:       "Machine",
								Name:       "test",
								APIVersion: clusterv1.GroupVersion.String(),
							},
						},
					},
					Spec: infrav3exp.OCIMachinePoolMachineSpec{
						OCID:         common.String("id-2"),
						InstanceName: common.String("name-2"),
						ProviderID:   common.String("id-2"),
						MachineType:  infrav3exp.Managed,
					},
				}, &clusterv1.Machine{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "test",
						Namespace: "test",
						Labels: map[string]string{
							clusterv1.ClusterNameLabel:     "test-cluster",
							clusterv1.MachinePoolNameLabel: "test",
						},
					},
					Spec: clusterv1.MachineSpec{},
				}).Build()
				t.deletePoolMachines = make([]clusterv1.Machine, 0)
				r.Client = interceptor.NewClient(fakeClient, interceptor.Funcs{
					Create: func(ctx context.Context, client client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
						m := obj.(*infrav3exp.OCIMachinePoolMachine)
						t.createPoolMachines = append(t.createPoolMachines, *m)
						return client.Create(ctx, obj, opts...)
					},
					Delete: func(ctx context.Context, client client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
						m := obj.(*clusterv1.Machine)
						t.deletePoolMachines = append(t.deletePoolMachines, *m)
						return nil
					},
				})
				okeClient.EXPECT().GetNodePool(gomock.Any(), gomock.Eq(oke.GetNodePoolRequest{
					NodePoolId: common.String("test"),
				})).
					Return(oke.GetNodePoolResponse{
						NodePool: oke.NodePool{
							Id:             common.String("test"),
							LifecycleState: oke.NodePoolLifecycleStateCreating,
							FreeformTags:   tags,
							Nodes: []oke.Node{{
								Id:             common.String("id-1"),
								Name:           common.String("name-1"),
								LifecycleState: oke.NodeLifecycleStateCreating,
							}},
						},
					}, nil)
			},
			validate: func(g *WithT, t *test) {
				g.Expect(len(t.createPoolMachines)).To(Equal(1))
				createMachine := t.createPoolMachines[0]
				g.Expect(createMachine.Spec.MachineType).To(Equal(infrav3exp.Managed))
				g.Expect(*createMachine.Spec.InstanceName).To(Equal("name-1"))
				g.Expect(*createMachine.Spec.ProviderID).To(Equal("id-1"))
				g.Expect(*createMachine.Spec.OCID).To(Equal("id-1"))

				g.Expect(ms.OCIManagedMachinePool.Status.NodepoolLifecycleState).To(Equal("CREATING"))

				g.Expect(len(t.deletePoolMachines)).To(Equal(1))
				deleteMachine := t.deletePoolMachines[0]
				g.Expect(deleteMachine.Name).To(Equal("test"))
			},
		},
		{
			name:               "node pool create",
			errorExpected:      false,
			expectedEvent:      "Created new Node Pool: test",
			conditionAssertion: []conditionAssertion{{infrav3exp.NodePoolReadyCondition, corev1.ConditionFalse, clusterv1.ConditionSeverityInfo, infrav3exp.NodePoolNotReadyReason}},
			testSpecificSetup: func(t *test, machinePoolScope *scope.ManagedMachinePoolScope, okeClient *mock_containerengine.MockClient) {
				ociManagedMachinePool.Spec.ID = nil
				okeClient.EXPECT().ListNodePools(gomock.Any(), gomock.Any()).
					Return(oke.ListNodePoolsResponse{}, nil)
				okeClient.EXPECT().CreateNodePool(gomock.Any(), gomock.Any()).
					Return(oke.CreateNodePoolResponse{OpcWorkRequestId: common.String("wr-id")}, nil)
				okeClient.EXPECT().GetWorkRequest(gomock.Any(), gomock.Any()).
					Return(oke.GetWorkRequestResponse{WorkRequest: oke.WorkRequest{
						Resources: []oke.WorkRequestResource{
							{
								Identifier: common.String("node-pool"),
								EntityType: common.String("nodepool"),
							},
						},
					}}, nil)
				okeClient.EXPECT().GetNodePool(gomock.Any(), gomock.Any()).
					Return(oke.GetNodePoolResponse{
						NodePool: oke.NodePool{
							Id:             common.String("test"),
							LifecycleState: oke.NodePoolLifecycleStateCreating,
							FreeformTags:   tags,
						},
					}, nil)
			},
		},
		{
			name:               "node pool is created, no update",
			errorExpected:      false,
			conditionAssertion: []conditionAssertion{{infrav3exp.NodePoolReadyCondition, corev1.ConditionTrue, "", ""}},
			testSpecificSetup: func(t *test, machinePoolScope *scope.ManagedMachinePoolScope, okeClient *mock_containerengine.MockClient) {
				okeClient.EXPECT().GetNodePool(gomock.Any(), gomock.Eq(oke.GetNodePoolRequest{
					NodePoolId: common.String("test"),
				})).
					Return(oke.GetNodePoolResponse{
						NodePool: oke.NodePool{
							Id:                common.String("id"),
							LifecycleState:    oke.NodePoolLifecycleStateActive,
							ClusterId:         common.String("cluster-id"),
							Name:              common.String("test"),
							CompartmentId:     common.String("test-compartment"),
							KubernetesVersion: common.String("v1.24.5"),
							NodeMetadata:      map[string]string{"key1": "value1"},
							InitialNodeLabels: []oke.KeyValue{{
								Key:   common.String("key"),
								Value: common.String("value"),
							}},
							NodeShape: common.String("test-shape"),
							NodeShapeConfig: &oke.NodeShapeConfig{
								Ocpus:       common.Float32(2),
								MemoryInGBs: common.Float32(16),
							},
							NodeSourceDetails: oke.NodeSourceViaImageDetails{
								ImageId: common.String("test-image-id"),
							},
							FreeformTags: tags,
							SshPublicKey: common.String("test-ssh-public-key"),
							NodeConfigDetails: &oke.NodePoolNodeConfigDetails{
								Size: common.Int(3),
								PlacementConfigs: []oke.NodePoolPlacementConfigDetails{
									{
										AvailabilityDomain:    common.String("test-ad"),
										SubnetId:              common.String("subnet-id"),
										CapacityReservationId: common.String("cap-id"),
										FaultDomains:          []string{"fd-1", "fd-2"},
									},
								},
								NsgIds:                         []string{"nsg-id"},
								KmsKeyId:                       common.String("kms-key-id"),
								IsPvEncryptionInTransitEnabled: common.Bool(true),
								FreeformTags:                   tags,
								NodePoolPodNetworkOptionDetails: oke.OciVcnIpNativeNodePoolPodNetworkOptionDetails{
									PodSubnetIds:   []string{"pod-subnet-id"},
									MaxPodsPerNode: common.Int(31),
									PodNsgIds:      []string{"pod-nsg-id"},
								},
							},
							NodeEvictionNodePoolSettings: &oke.NodeEvictionNodePoolSettings{
								EvictionGraceDuration:           common.String("PT30M"),
								IsForceDeleteAfterGraceDuration: common.Bool(true),
							},
						},
					}, nil)
			},
		},
		{
			name:               "node pool in created, update",
			errorExpected:      false,
			conditionAssertion: []conditionAssertion{{infrav3exp.NodePoolReadyCondition, corev1.ConditionTrue, "", ""}},
			testSpecificSetup: func(t *test, machinePoolScope *scope.ManagedMachinePoolScope, okeClient *mock_containerengine.MockClient) {
				okeClient.EXPECT().GetNodePool(gomock.Any(), gomock.Eq(oke.GetNodePoolRequest{
					NodePoolId: common.String("test"),
				})).
					Return(oke.GetNodePoolResponse{
						NodePool: oke.NodePool{
							Id:                common.String("id"),
							LifecycleState:    oke.NodePoolLifecycleStateActive,
							ClusterId:         common.String("cluster-id"),
							Name:              common.String("test"),
							CompartmentId:     common.String("test-compartment"),
							KubernetesVersion: common.String("v1.23.5"),
							NodeMetadata:      map[string]string{"key1": "value1"},
							InitialNodeLabels: []oke.KeyValue{{
								Key:   common.String("key"),
								Value: common.String("value"),
							}},
							NodeShape: common.String("test-shape"),
							NodeShapeConfig: &oke.NodeShapeConfig{
								Ocpus:       common.Float32(2),
								MemoryInGBs: common.Float32(16),
							},
							NodeSourceDetails: oke.NodeSourceViaImageDetails{
								ImageId: common.String("test-image-id"),
							},
							FreeformTags: tags,
							SshPublicKey: common.String("test-ssh-public-key"),
							NodeConfigDetails: &oke.NodePoolNodeConfigDetails{
								Size: common.Int(3),
								PlacementConfigs: []oke.NodePoolPlacementConfigDetails{
									{
										AvailabilityDomain:    common.String("test-ad"),
										SubnetId:              common.String("subnet-id"),
										CapacityReservationId: common.String("cap-id"),
										FaultDomains:          []string{"fd-1", "fd-2"},
									},
								},
								NsgIds:                         []string{"nsg-id"},
								KmsKeyId:                       common.String("kms-key-id"),
								IsPvEncryptionInTransitEnabled: common.Bool(true),
								FreeformTags:                   tags,
								NodePoolPodNetworkOptionDetails: oke.OciVcnIpNativeNodePoolPodNetworkOptionDetails{
									PodSubnetIds:   []string{"pod-subnet-id"},
									MaxPodsPerNode: common.Int(31),
									PodNsgIds:      []string{"pod-nsg-id"},
								},
							},
							NodeEvictionNodePoolSettings: &oke.NodeEvictionNodePoolSettings{
								EvictionGraceDuration:           common.String("PT30M"),
								IsForceDeleteAfterGraceDuration: common.Bool(true),
							},
						},
					}, nil)
				okeClient.EXPECT().UpdateNodePool(gomock.Any(), gomock.Any()).
					Return(oke.UpdateNodePoolResponse{}, nil)
			},
		},
		{
			name:               "node pool update rejection is visible",
			errorExpected:      true,
			expectedError:      "failed to update Node Pool: maxPodsPerNode 110 exceeds the shape capacity of 31",
			expectedEvent:      "Warning ReconcileError failed to update Node Pool: maxPodsPerNode 110 exceeds the shape capacity of 31",
			conditionAssertion: []conditionAssertion{{infrav3exp.NodePoolReadyCondition, corev1.ConditionTrue, "", ""}},
			testSpecificSetup: func(t *test, machinePoolScope *scope.ManagedMachinePoolScope, okeClient *mock_containerengine.MockClient) {
				machinePoolScope.OCIManagedMachinePool.Spec.NodePoolNodeConfig.NodePoolPodNetworkOptionDetails.VcnIpNativePodNetworkOptions.MaxPodsPerNode = common.Int(110)
				okeClient.EXPECT().GetNodePool(gomock.Any(), gomock.Any()).Return(oke.GetNodePoolResponse{
					NodePool: oke.NodePool{
						Id:             common.String("test"),
						Name:           common.String("test"),
						NodeShape:      common.String("test-shape"),
						LifecycleState: oke.NodePoolLifecycleStateActive,
						FreeformTags:   tags,
						NodeConfigDetails: &oke.NodePoolNodeConfigDetails{
							Size: common.Int(3),
							NodePoolPodNetworkOptionDetails: oke.OciVcnIpNativeNodePoolPodNetworkOptionDetails{
								MaxPodsPerNode: common.Int(31),
							},
						},
					},
				}, nil)
				okeClient.EXPECT().UpdateNodePool(gomock.Any(), gomock.Any()).Return(oke.UpdateNodePoolResponse{},
					errors.New("maxPodsPerNode 110 exceeds the shape capacity of 31"))
			},
		},
		{
			name:                    "node pool in error state",
			errorExpected:           true,
			expectedFailureMessages: []string{"test error!", "Node Pool status FAILED is unexpected"},
			conditionAssertion:      []conditionAssertion{{infrav3exp.NodePoolReadyCondition, corev1.ConditionFalse, clusterv1.ConditionSeverityError, infrav3exp.NodePoolProvisionFailedReason}},
			testSpecificSetup: func(t *test, machinePoolScope *scope.ManagedMachinePoolScope, okeClient *mock_containerengine.MockClient) {
				okeClient.EXPECT().GetNodePool(gomock.Any(), gomock.Eq(oke.GetNodePoolRequest{
					NodePoolId: common.String("test"),
				})).
					Return(oke.GetNodePoolResponse{
						NodePool: oke.NodePool{
							Id:             common.String("test"),
							LifecycleState: oke.NodePoolLifecycleStateFailed,
							FreeformTags:   tags,
							Nodes: []oke.Node{
								{
									NodeError: &oke.NodeError{
										Message: common.String("test error!"),
									},
								},
							},
						},
					}, nil)
			},
		},
		{
			name:          "node pool in update state",
			errorExpected: false,
			testSpecificSetup: func(t *test, machinePoolScope *scope.ManagedMachinePoolScope, okeClient *mock_containerengine.MockClient) {
				pool := machinePoolScope.OCIManagedMachinePool
				pool.Status.Ready = true
				v1beta1conditions.MarkTrue(pool, infrav3exp.NodePoolReadyCondition)
				conditions.Set(pool, metav1.Condition{
					Type:   string(infrav3exp.NodePoolReadyCondition),
					Status: metav1.ConditionTrue,
					Reason: clusterv1.ReadyReason,
				})
				okeClient.EXPECT().GetNodePool(gomock.Any(), gomock.Eq(oke.GetNodePoolRequest{
					NodePoolId: common.String("test"),
				})).
					Return(oke.GetNodePoolResponse{
						NodePool: oke.NodePool{
							Id:             common.String("test"),
							LifecycleState: oke.NodePoolLifecycleStateUpdating,
							FreeformTags:   tags,
						},
					}, nil)
			},
			validate: func(g *WithT, _ *test) {
				g.Expect(ociManagedMachinePool.Status.NodepoolLifecycleState).To(Equal(string(oke.NodePoolLifecycleStateUpdating)))
				g.Expect(ociManagedMachinePool.Status.Ready).To(BeTrue())
				g.Expect(v1beta1conditions.IsTrue(ociManagedMachinePool, infrav3exp.NodePoolReadyCondition)).To(BeTrue())
				g.Expect(conditions.IsTrue(ociManagedMachinePool, string(infrav3exp.NodePoolReadyCondition))).To(BeTrue())
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			defer teardown(t, g)
			setup(t, g)
			tc.testSpecificSetup(&tc, ms, okeClient)
			ctx := context.Background()
			_, err := r.reconcileNormal(ctx, log.FromContext(ctx), ms)
			if tc.expectedError != "" {
				g.Expect(err).To(MatchError(tc.expectedError))
			}
			if len(tc.conditionAssertion) > 0 {
				expectConditions(g, ociManagedMachinePool, tc.conditionAssertion)
			}
			if tc.errorExpected {
				g.Expect(err).To(Not(BeNil()))
			} else {
				g.Expect(err).To(BeNil())
			}
			if tc.expectedEvent != "" {
				g.Eventually(recorder.Events).Should(Receive(ContainSubstring(tc.expectedEvent)))
			}
			if len(tc.expectedFailureMessages) > 0 {
				g.Expect(tc.expectedFailureMessages).To(Equal(ms.OCIManagedMachinePool.Status.Deprecated.V1Beta1.FailureMessages))
			}
			if tc.validate != nil {
				tc.validate(g, &tc)
			}
		})
	}
}

func TestDeletionFunction(t *testing.T) {
	var (
		r                     OCIManagedMachinePoolReconciler
		mockCtrl              *gomock.Controller
		recorder              *record.FakeRecorder
		ociManagedMachinePool *infrav3exp.OCIManagedMachinePool
		okeClient             *mock_containerengine.MockClient
		ms                    *scope.ManagedMachinePoolScope
	)

	tags := make(map[string]string)
	tags[ociutil.CreatedBy] = ociutil.OCIClusterAPIProvider
	tags[ociutil.ClusterResourceIdentifier] = "resource_uid"

	setup := func(t *testing.T, g *WithT) {
		var err error
		mockCtrl = gomock.NewController(t)
		client := fake.NewClientBuilder().WithStatusSubresource(&infrav3exp.OCIMachinePoolMachine{}).WithScheme(testScheme()).WithObjects(getSecret()).Build()
		okeClient = mock_containerengine.NewMockClient(mockCtrl)
		machinePool := getMachinePool()
		ociManagedMachinePool = getOCIManagedMachinePool()
		conditions.Set(ociManagedMachinePool, metav1.Condition{
			Type:   string(infrav3exp.NodePoolReadyCondition),
			Status: metav1.ConditionTrue,
			Reason: clusterv1.ReadyReason,
		})
		ociCluster := getOCIManagedClusterWithOwner()
		ociManagedControlPlane := infrastructurev1beta3.OCIManagedControlPlane{
			Spec: infrastructurev1beta3.OCIManagedControlPlaneSpec{
				ID: common.String("cluster-id"),
			},
			Status: infrastructurev1beta3.OCIManagedControlPlaneStatus{
				Initialization: infrastructurev1beta3.OCIManagedControlPlaneInitializationStatus{ControlPlaneInitialized: common.Bool(true)},
			},
		}
		ms, err = scope.NewManagedMachinePoolScope(scope.ManagedMachinePoolScopeParams{
			ContainerEngineClient:  okeClient,
			OCIManagedCluster:      ociCluster,
			Cluster:                getCluster(),
			Client:                 client,
			OCIManagedMachinePool:  ociManagedMachinePool,
			MachinePool:            machinePool,
			OCIManagedControlPlane: &ociManagedControlPlane,
		})

		recorder = record.NewFakeRecorder(2)
		r = OCIManagedMachinePoolReconciler{
			Client:   client,
			Scheme:   testScheme(),
			Recorder: recorder,
		}
		g.Expect(err).To(BeNil())
	}
	teardown := func(t *testing.T, g *WithT) {
		mockCtrl.Finish()
	}
	tests := []struct {
		name                    string
		errorExpected           bool
		expectedEvent           string
		eventNotExpected        string
		conditionAssertion      []conditionAssertion
		testSpecificSetup       func(machinePoolScope *scope.ManagedMachinePoolScope, okeClient *mock_containerengine.MockClient)
		expectedFailureMessages []string
		expectNotFound          bool
	}{
		{
			name:               "node pool to be deleted",
			errorExpected:      false,
			conditionAssertion: []conditionAssertion{{infrav3exp.NodePoolReadyCondition, corev1.ConditionFalse, clusterv1.ConditionSeverityWarning, infrav3exp.NodePoolDeletionInProgress}},
			testSpecificSetup: func(machinePoolScope *scope.ManagedMachinePoolScope, okeClient *mock_containerengine.MockClient) {
				okeClient.EXPECT().GetNodePool(gomock.Any(), gomock.Eq(oke.GetNodePoolRequest{
					NodePoolId: common.String("test"),
				})).
					Return(oke.GetNodePoolResponse{
						NodePool: oke.NodePool{
							Id:             common.String("test"),
							LifecycleState: oke.NodePoolLifecycleStateActive,
							FreeformTags:   tags,
						},
					}, nil)
				okeClient.EXPECT().DeleteNodePool(gomock.Any(), gomock.Eq(oke.DeleteNodePoolRequest{
					NodePoolId: common.String("test"),
				})).
					Return(oke.DeleteNodePoolResponse{}, nil)
			},
		},
		{
			name:               "node pool not found",
			expectNotFound:     true,
			errorExpected:      false,
			conditionAssertion: []conditionAssertion{{infrav3exp.NodePoolNotFoundReason, corev1.ConditionTrue, "", ""}},
			testSpecificSetup: func(machinePoolScope *scope.ManagedMachinePoolScope, okeClient *mock_containerengine.MockClient) {
				okeClient.EXPECT().GetNodePool(gomock.Any(), gomock.Eq(oke.GetNodePoolRequest{
					NodePoolId: common.String("test"),
				})).
					Return(oke.GetNodePoolResponse{}, ociutil.ErrNotFound)
			},
		},
		{
			name:               "node pool ",
			expectNotFound:     true,
			errorExpected:      false,
			conditionAssertion: []conditionAssertion{{infrav3exp.NodePoolNotFoundReason, corev1.ConditionTrue, "", ""}},
			testSpecificSetup: func(machinePoolScope *scope.ManagedMachinePoolScope, okeClient *mock_containerengine.MockClient) {
				okeClient.EXPECT().GetNodePool(gomock.Any(), gomock.Eq(oke.GetNodePoolRequest{
					NodePoolId: common.String("test"),
				})).
					Return(oke.GetNodePoolResponse{}, ociutil.ErrNotFound)
			},
		},
		{
			name:               "node pool deleting",
			errorExpected:      false,
			conditionAssertion: []conditionAssertion{{infrav3exp.NodePoolReadyCondition, corev1.ConditionFalse, clusterv1.ConditionSeverityWarning, infrav3exp.NodePoolDeletionInProgress}},
			testSpecificSetup: func(machinePoolScope *scope.ManagedMachinePoolScope, okeClient *mock_containerengine.MockClient) {
				okeClient.EXPECT().GetNodePool(gomock.Any(), gomock.Eq(oke.GetNodePoolRequest{
					NodePoolId: common.String("test"),
				})).
					Return(oke.GetNodePoolResponse{
						NodePool: oke.NodePool{
							Id:             common.String("test"),
							LifecycleState: oke.NodePoolLifecycleStateDeleting,
							FreeformTags:   tags,
						},
					}, nil)
			},
		},
		{
			name:               "node pool deleted",
			errorExpected:      false,
			conditionAssertion: []conditionAssertion{{infrav3exp.NodePoolReadyCondition, corev1.ConditionFalse, clusterv1.ConditionSeverityWarning, infrav3exp.NodePoolDeletedReason}},
			testSpecificSetup: func(machinePoolScope *scope.ManagedMachinePoolScope, okeClient *mock_containerengine.MockClient) {
				okeClient.EXPECT().GetNodePool(gomock.Any(), gomock.Eq(oke.GetNodePoolRequest{
					NodePoolId: common.String("test"),
				})).
					Return(oke.GetNodePoolResponse{
						NodePool: oke.NodePool{
							Id:             common.String("test"),
							LifecycleState: oke.NodePoolLifecycleStateDeleted,
							FreeformTags:   tags,
						},
					}, nil)
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			defer teardown(t, g)
			setup(t, g)
			tc.testSpecificSetup(ms, okeClient)
			ctx := context.Background()
			_, err := r.reconcileDelete(ctx, ms)
			if tc.expectNotFound {
				condition := conditions.Get(ociManagedMachinePool, string(infrav3exp.NodePoolReadyCondition))
				g.Expect(condition).NotTo(BeNil())
				g.Expect(condition.Status).To(Equal(metav1.ConditionFalse))
				g.Expect(condition.Reason).To(Equal(infrav3exp.NodePoolNotFoundReason))
				g.Expect(conditions.Get(ociManagedMachinePool, infrav3exp.NodePoolNotFoundReason)).To(BeNil())
			}
			if len(tc.conditionAssertion) > 0 {
				expectConditions(g, ociManagedMachinePool, tc.conditionAssertion)
			}
			if tc.errorExpected {
				g.Expect(err).To(Not(BeNil()))
			} else {
				g.Expect(err).To(BeNil())
			}
			if tc.expectedEvent != "" {
				g.Eventually(recorder.Events).Should(Receive(ContainSubstring(tc.expectedEvent)))
			}
			if len(tc.expectedFailureMessages) > 0 {
				g.Expect(tc.expectedFailureMessages).To(Equal(ms.OCIManagedMachinePool.Status.Deprecated.V1Beta1.FailureMessages))
			}
		})
	}
}

func getOCIManagedMachinePoolWithNoOwner() *infrav3exp.OCIManagedMachinePool {
	ociMachine := getOCIManagedMachinePool()
	ociMachine.OwnerReferences = []metav1.OwnerReference{}
	return ociMachine
}

func getOCIManagedMachinePool() *infrav3exp.OCIManagedMachinePool {
	return &infrav3exp.OCIManagedMachinePool{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test",
			Namespace: "test",
			UID:       "uid",
			Labels: map[string]string{
				clusterv1.ClusterNameLabel: "test-cluster",
			},
			OwnerReferences: []metav1.OwnerReference{
				{
					Name:       "test-cluster",
					Kind:       "Cluster",
					APIVersion: clusterv1.GroupVersion.String(),
				},
				{
					Name:       "test",
					Kind:       "MachinePool",
					APIVersion: clusterv1.GroupVersion.String(),
				},
			},
		},
		Spec: infrav3exp.OCIManagedMachinePoolSpec{
			ID:           common.String("test"),
			NodeMetadata: map[string]string{"key1": "value1"},
			InitialNodeLabels: []infrav3exp.KeyValue{{
				Key:   common.String("key"),
				Value: common.String("value"),
			}},
			Version:   common.String("v1.24.5"),
			NodeShape: "test-shape",
			NodeShapeConfig: &infrav3exp.NodeShapeConfig{
				Ocpus:       common.String("2"),
				MemoryInGBs: common.String("16"),
			},
			NodeSourceViaImage: &infrav3exp.NodeSourceViaImage{
				ImageId: common.String("test-image-id"),
			},
			SshPublicKey: "test-ssh-public-key",
			NodePoolNodeConfig: &infrav3exp.NodePoolNodeConfig{
				PlacementConfigs: []infrav3exp.PlacementConfig{
					{
						AvailabilityDomain:    common.String("test-ad"),
						SubnetName:            common.String("worker-subnet"),
						CapacityReservationId: common.String("cap-id"),
						FaultDomains:          []string{"fd-1", "fd-2"},
					},
				},
				NsgNames:                       []string{"worker-nsg"},
				KmsKeyId:                       common.String("kms-key-id"),
				IsPvEncryptionInTransitEnabled: common.Bool(true),
				NodePoolPodNetworkOptionDetails: &infrav3exp.NodePoolPodNetworkOptionDetails{
					CniType: infrastructurev1beta3.VCNNativeCNI,
					VcnIpNativePodNetworkOptions: infrav3exp.VcnIpNativePodNetworkOptions{
						SubnetNames:    []string{"pod-subnet"},
						MaxPodsPerNode: common.Int(31),
						NSGNames:       []string{"pod-nsg"},
					},
				},
			},
			NodeEvictionNodePoolSettings: &infrav3exp.NodeEvictionNodePoolSettings{
				EvictionGraceDuration:           common.String("PT30M"),
				IsForceDeleteAfterGraceDuration: common.Bool(true),
			},
		},
	}
}

func getMachinePool() *clusterv1.MachinePool {
	replicas := int32(3)
	machinePool := &clusterv1.MachinePool{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test",
			Namespace: "test",
		},
		Spec: clusterv1.MachinePoolSpec{
			Replicas: &replicas,
			Template: clusterv1.MachineTemplateSpec{},
		},
	}
	return machinePool
}

func getCluster() *clusterv1.Cluster {
	infraRef := clusterv1.ContractVersionedObjectReference{
		Name: "oci-cluster",
		Kind: "OCICluster",
	}
	return &clusterv1.Cluster{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-cluster",
			Namespace: "test",
		},
		Spec: clusterv1.ClusterSpec{
			InfrastructureRef: infraRef,
		},
		Status: clusterv1.ClusterStatus{
			Initialization: clusterv1.ClusterInitializationStatus{
				InfrastructureProvisioned: common.Bool(true),
			},
		},
	}
}

func getPausedCluster() *clusterv1.Cluster {
	cluster := getCluster()
	cluster.Spec.Paused = common.Bool(true)
	return cluster
}

func expectConditions(g *WithT, m *infrav3exp.OCIManagedMachinePool, expected []conditionAssertion) {
	g.Expect(len(m.GetV1Beta1Conditions())).To(BeNumerically(">=", len(expected)), "number of conditions")
	for _, c := range expected {
		actual := v1beta1conditions.Get(m, c.conditionType)
		g.Expect(actual).To(Not(BeNil()))
		g.Expect(actual.Type).To(Equal(c.conditionType))
		g.Expect(actual.Status).To(Equal(c.status))
		g.Expect(actual.Severity).To(Equal(c.severity))
		g.Expect(actual.Reason).To(Equal(c.reason))
	}
}
