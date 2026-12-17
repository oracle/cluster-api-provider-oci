/*
Copyright (c) 2021, 2022 Oracle and/or its affiliates.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controllers

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	. "github.com/onsi/gomega"
	infrastructurev1beta3 "github.com/oracle/cluster-api-provider-oci/api/v1beta3"
	"github.com/oracle/cluster-api-provider-oci/cloud/ociutil"
	"github.com/oracle/cluster-api-provider-oci/cloud/scope"
	"github.com/oracle/cluster-api-provider-oci/cloud/services/computemanagement/mock_computemanagement"
	infrav3exp "github.com/oracle/cluster-api-provider-oci/exp/api/v1beta3"
	"github.com/oracle/oci-go-sdk/v65/common"
	"github.com/oracle/oci-go-sdk/v65/core"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/util/conditions"
	v1beta1conditions "sigs.k8s.io/cluster-api/util/conditions/deprecated/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

var (
	MockTestRegion = "us-austin-1"
)

// testScheme returns a runtime.Scheme with all API types used by tests registered.
func testScheme() *runtime.Scheme {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	_ = clusterv1.AddToScheme(scheme)
	_ = clusterv1beta1.AddToScheme(scheme)
	_ = infrastructurev1beta3.AddToScheme(scheme)
	_ = infrav3exp.AddToScheme(scheme)
	return scheme
}

func TestInstancePoolResizeReadiness(t *testing.T) {
	for _, tc := range []struct {
		name              string
		responseState     core.InstancePoolLifecycleStateEnum
		wantInstanceReady metav1.ConditionStatus
		wantRequeueAfter  time.Duration
	}{
		{
			name: "update returns scaling", responseState: core.InstancePoolLifecycleStateScaling,
			wantInstanceReady: metav1.ConditionFalse, wantRequeueAfter: 5 * time.Minute,
		},
		{
			name:              "update omits lifecycle state",
			wantInstanceReady: metav1.ConditionTrue, wantRequeueAfter: 5 * time.Minute,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			ctx := context.Background()
			pool := getOCIMachinePool()
			pool.Spec.OCID = common.String("pool-test")
			pool.Status.Ready = true
			pool.Spec.InstanceConfiguration = infrav3exp.InstanceConfiguration{
				InstanceConfigurationId: common.String("config-test"),
				Shape:                   common.String("test-shape"),
			}
			machinePool := getMachinePool()
			machinePool.Spec.Template.Spec.Bootstrap.DataSecretName = common.String("bootstrap")
			replicas := int32(2)
			machinePool.Spec.Replicas = &replicas
			cluster := getCluster()
			infra := getOCIClusterWithOwner()
			infra.Name = cluster.Spec.InfrastructureRef.Name
			member := &infrav3exp.OCIMachinePoolMachine{
				ObjectMeta: metav1.ObjectMeta{Name: "existing-member", Namespace: pool.Namespace, Labels: map[string]string{
					clusterv1.ClusterNameLabel:     cluster.Name,
					clusterv1.MachinePoolNameLabel: machinePool.Name,
				}},
				Spec:   infrav3exp.OCIMachinePoolMachineSpec{OCID: common.String("existing-instance")},
				Status: infrav3exp.OCIMachinePoolMachineStatus{Initialization: infrav3exp.OCIMachinePoolMachineInitializationStatus{Provisioned: common.Bool(true)}},
			}
			scheme := testScheme()
			live := fake.NewClientBuilder().WithScheme(scheme).
				WithObjects(pool, member, getSecret(), machinePool, cluster, infra).WithStatusSubresource(pool, member).Build()
			compute := mock_computemanagement.NewMockClient(gomock.NewController(t))
			tags := ociutil.BuildClusterTags(infra.Spec.OCIResourceIdentifier)
			instancePool := core.InstancePool{
				Id: pool.Spec.OCID, LifecycleState: core.InstancePoolLifecycleStateRunning, Size: common.Int(1),
				InstanceConfigurationId: pool.Spec.InstanceConfiguration.InstanceConfigurationId, FreeformTags: tags,
			}
			compute.EXPECT().GetInstancePool(gomock.Any(), core.GetInstancePoolRequest{InstancePoolId: pool.Spec.OCID}).
				Return(core.GetInstancePoolResponse{InstancePool: instancePool}, nil)
			compute.EXPECT().GetInstanceConfiguration(gomock.Any(), gomock.Any()).
				Return(core.GetInstanceConfigurationResponse{InstanceConfiguration: core.InstanceConfiguration{
					Id: pool.Spec.InstanceConfiguration.InstanceConfigurationId,
					InstanceDetails: core.ComputeInstanceDetails{LaunchDetails: &core.InstanceConfigurationLaunchInstanceDetails{
						FreeformTags: tags, CompartmentId: common.String(infra.Spec.CompartmentId), Shape: pool.Spec.InstanceConfiguration.Shape,
						CreateVnicDetails: &core.InstanceConfigurationCreateVnicDetails{
							FreeformTags: tags, NsgIds: []string{"worker-nsg-id"}, SubnetId: common.String("worker-subnet-id"),
						},
						SourceDetails: core.InstanceConfigurationInstanceSourceViaImageDetails{},
						Metadata:      map[string]string{"user_data": "dGVzdA=="},
					}},
				}}, nil)
			compute.EXPECT().ListInstancePoolInstances(gomock.Any(), gomock.Any()).
				Return(core.ListInstancePoolInstancesResponse{Items: []core.InstanceSummary{
					{Id: member.Spec.OCID, DisplayName: common.String(member.Name), State: common.String("Running")},
				}}, nil)
			compute.EXPECT().UpdateInstancePool(gomock.Any(), gomock.Any()).
				DoAndReturn(func(_ context.Context, req core.UpdateInstancePoolRequest) (core.UpdateInstancePoolResponse, error) {
					g.Expect(req.Size).To(Equal(common.Int(int(replicas))))
					updated := instancePool
					updated.Size = req.Size
					updated.LifecycleState = tc.responseState
					return core.UpdateInstancePoolResponse{InstancePool: updated}, nil
				})
			compute.EXPECT().ListInstanceConfigurations(gomock.Any(), gomock.Any()).
				Return(core.ListInstanceConfigurationsResponse{}, nil)

			provider, err := scope.MockNewClientProvider(scope.MockOCIClients{ComputeManagementClient: compute})
			g.Expect(err).NotTo(HaveOccurred())
			r := &OCIMachinePoolReconciler{
				Client: live, Scheme: scheme, ClientProvider: provider,
				Region: scope.MockTestRegion, Recorder: record.NewFakeRecorder(10),
			}
			key := client.ObjectKeyFromObject(pool)
			result, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: key})
			stored := &infrav3exp.OCIMachinePool{}
			g.Expect(live.Get(ctx, key, stored)).To(Succeed())
			g.Expect(err).NotTo(HaveOccurred())
			modernReady := conditions.Get(stored, clusterv1.ReadyCondition)
			g.Expect(modernReady).To(HaveField("Status", tc.wantInstanceReady))
			legacyReady := v1beta1conditions.Get(stored, clusterv1.ReadyCondition)
			g.Expect(legacyReady).To(HaveField("Status", corev1.ConditionStatus(tc.wantInstanceReady)))
			g.Expect(legacyReady.Reason).To(Equal(modernReady.Reason))
			g.Expect(v1beta1conditions.Get(stored, infrav3exp.InstancePoolReadyCondition)).
				To(HaveField("Status", corev1.ConditionStatus(tc.wantInstanceReady)))
			g.Expect(conditions.Get(stored, string(infrav3exp.InstancePoolReadyCondition))).To(HaveField("Status", tc.wantInstanceReady))
			g.Expect(result.RequeueAfter).To(Equal(tc.wantRequeueAfter))
			g.Expect(stored.Status.Ready).To(BeTrue())
			g.Expect(stored.Status.Initialization.Provisioned).To(Equal(common.Bool(true)))
		})
	}
}

func TestInstancePoolCleansUpOldTemplateBeforePublishingReadiness(t *testing.T) {
	g := NewWithT(t)
	ctx := context.Background()
	pool := getOCIMachinePool()
	pool.Spec.OCID = common.String("pool-test")
	oldConfigID, newConfigID := common.String("old-config"), common.String("new-config")
	pool.Spec.InstanceConfiguration = infrav3exp.InstanceConfiguration{
		InstanceConfigurationId: oldConfigID,
		Shape:                   common.String("test-shape"),
	}
	pool.Annotations = map[string]string{
		scope.InstanceConfigurationHashAnnotation: "recorded-config-hash",
		scope.BootstrapDataHashAnnotation:         "recorded-bootstrap-hash",
	}
	pool.Status.Ready = true
	v1beta1conditions.MarkTrue(pool, infrav3exp.InstancePoolReadyCondition)
	conditions.Set(pool, metav1.Condition{
		Type: string(infrav3exp.InstancePoolReadyCondition), Status: metav1.ConditionTrue, Reason: clusterv1.ReadyReason,
	})

	machinePool := getMachinePool()
	machinePool.Spec.Template.Spec.Bootstrap.DataSecretName = common.String("bootstrap")
	cluster := getCluster()
	infra := getOCIClusterWithOwner()
	infra.Name = cluster.Spec.InfrastructureRef.Name
	scheme := testScheme()
	live := fake.NewClientBuilder().WithScheme(scheme).
		WithObjects(pool, getSecret(), machinePool, cluster, infra).WithStatusSubresource(pool).Build()
	conditionErr := errors.New("readiness condition patch rejected")
	c := interceptor.NewClient(live, interceptor.Funcs{
		SubResourcePatch: func(ctx context.Context, c client.Client, subresource string, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
			if subresource == "status" && obj.GetUID() == pool.UID {
				data, err := patch.Data(obj)
				if err != nil {
					return err
				}
				if bytes.Contains(data, []byte(`"type":"InstancePoolReady"`)) {
					return conditionErr
				}
			}
			return c.SubResource(subresource).Patch(ctx, obj, patch, opts...)
		},
	})

	compute := mock_computemanagement.NewMockClient(gomock.NewController(t))
	compute.EXPECT().GetInstancePool(gomock.Any(), core.GetInstancePoolRequest{InstancePoolId: pool.Spec.OCID}).
		Return(core.GetInstancePoolResponse{InstancePool: core.InstancePool{
			Id: pool.Spec.OCID, LifecycleState: core.InstancePoolLifecycleStateScaling,
		}}, nil)
	compute.EXPECT().GetInstanceConfiguration(gomock.Any(), core.GetInstanceConfigurationRequest{InstanceConfigurationId: oldConfigID}).
		Return(core.GetInstanceConfigurationResponse{InstanceConfiguration: core.InstanceConfiguration{
			Id: oldConfigID,
			InstanceDetails: core.ComputeInstanceDetails{LaunchDetails: &core.InstanceConfigurationLaunchInstanceDetails{
				Shape: common.String("old-shape"),
			}},
		}}, nil)
	compute.EXPECT().CreateInstanceConfiguration(gomock.Any(), gomock.Any()).
		Return(core.CreateInstanceConfigurationResponse{InstanceConfiguration: core.InstanceConfiguration{Id: newConfigID}}, nil)
	tags := ociutil.BuildClusterTags(infra.Spec.OCIResourceIdentifier)
	compute.EXPECT().ListInstanceConfigurations(gomock.Any(), gomock.Any()).
		Return(core.ListInstanceConfigurationsResponse{Items: []core.InstanceConfigurationSummary{
			{Id: newConfigID, DisplayName: common.String(pool.Name + "-new"), FreeformTags: tags},
			{Id: oldConfigID, DisplayName: common.String(pool.Name + "-old"), FreeformTags: tags},
		}}, nil).MaxTimes(1)
	key := client.ObjectKeyFromObject(pool)
	deletedOldConfig := false
	compute.EXPECT().DeleteInstanceConfiguration(gomock.Any(), core.DeleteInstanceConfigurationRequest{InstanceConfigurationId: oldConfigID}).
		DoAndReturn(func(ctx context.Context, _ core.DeleteInstanceConfigurationRequest) (core.DeleteInstanceConfigurationResponse, error) {
			stored := &infrav3exp.OCIMachinePool{}
			g.Expect(live.Get(ctx, key, stored)).To(Succeed())
			g.Expect(stored.Spec.InstanceConfiguration.InstanceConfigurationId).To(Equal(newConfigID))
			deletedOldConfig = true
			return core.DeleteInstanceConfigurationResponse{}, nil
		}).MaxTimes(1)

	provider, err := scope.MockNewClientProvider(scope.MockOCIClients{ComputeManagementClient: compute})
	g.Expect(err).NotTo(HaveOccurred())
	r := &OCIMachinePoolReconciler{
		Client: c, Scheme: scheme, ClientProvider: provider,
		Region: scope.MockTestRegion, Recorder: record.NewFakeRecorder(10),
	}
	_, err = r.Reconcile(ctx, reconcile.Request{NamespacedName: key})
	g.Expect(err).To(MatchError(ContainSubstring(conditionErr.Error())))
	stored := &infrav3exp.OCIMachinePool{}
	g.Expect(live.Get(ctx, key, stored)).To(Succeed())
	g.Expect(stored.Spec.InstanceConfiguration.InstanceConfigurationId).To(Equal(newConfigID))
	g.Expect(deletedOldConfig).To(BeTrue(), "the condition write failure must allow cleanup of the old template")
}

func TestInstancePoolReadinessWhenTemplateLookupTimesOut(t *testing.T) {
	for _, tc := range []struct {
		name              string
		lifecycle         core.InstancePoolLifecycleStateEnum
		wantReady         metav1.ConditionStatus
		previouslyUnready bool
		legacyFailure     bool
	}{
		{name: "provisioning pool", lifecycle: core.InstancePoolLifecycleStateProvisioning, wantReady: metav1.ConditionFalse},
		{name: "starting pool", lifecycle: core.InstancePoolLifecycleStateStarting, wantReady: metav1.ConditionFalse},
		{name: "scaling pool", lifecycle: core.InstancePoolLifecycleStateScaling, wantReady: metav1.ConditionFalse},
		{name: "stopping pool", lifecycle: core.InstancePoolLifecycleStateStopping, wantReady: metav1.ConditionFalse},
		{name: "terminating pool", lifecycle: core.InstancePoolLifecycleStateTerminating, wantReady: metav1.ConditionFalse},
		{name: "stopped pool", lifecycle: core.InstancePoolLifecycleStateStopped, wantReady: metav1.ConditionFalse},
		{name: "terminated pool", lifecycle: core.InstancePoolLifecycleStateTerminated, wantReady: metav1.ConditionFalse},
		{name: "lookup omits lifecycle state", wantReady: metav1.ConditionTrue},
		{name: "running pool", lifecycle: core.InstancePoolLifecycleStateRunning, wantReady: metav1.ConditionTrue},
		{name: "running pool with a stale legacy member failure", lifecycle: core.InstancePoolLifecycleStateRunning, legacyFailure: true, wantReady: metav1.ConditionTrue},
		{name: "previously unready running pool", lifecycle: core.InstancePoolLifecycleStateRunning, previouslyUnready: true, wantReady: metav1.ConditionFalse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			ctx := context.Background()
			pool := getOCIMachinePool()
			pool.Spec.OCID = common.String("pool-test")
			pool.Spec.InstanceConfiguration.InstanceConfigurationId = common.String("config-test")
			pool.Status.Ready = true
			v1beta1conditions.MarkTrue(pool, infrav3exp.InstancePoolReadyCondition)
			for _, typ := range []string{clusterv1.ReadyCondition, string(infrav3exp.InstancePoolReadyCondition), string(infrav3exp.LaunchTemplateReadyCondition)} {
				conditions.Set(pool, metav1.Condition{Type: typ, Status: metav1.ConditionTrue, Reason: clusterv1.ReadyReason})
			}
			if tc.previouslyUnready {
				v1beta1conditions.MarkFalse(pool, infrav3exp.InstancePoolReadyCondition, infrav3exp.InstancePoolNotReadyReason, clusterv1.ConditionSeverityInfo, "")
				for _, typ := range []string{clusterv1.ReadyCondition, string(infrav3exp.InstancePoolReadyCondition)} {
					conditions.Set(pool, metav1.Condition{Type: typ, Status: metav1.ConditionFalse, Reason: infrav3exp.InstancePoolNotReadyReason})
				}
			}
			if tc.legacyFailure {
				v1beta1conditions.MarkFalse(pool, clusterv1.ReadyCondition, infrav3exp.FailedToCreateNewMachinesReason, clusterv1.ConditionSeverityWarning, "")
			}
			owner := getMachinePool()
			owner.Spec.Template.Spec.Bootstrap.DataSecretName = common.String("bootstrap")
			cluster := getCluster()
			ociCluster := getOCIClusterWithOwner()
			ociCluster.Name = cluster.Spec.InfrastructureRef.Name
			scheme := testScheme()
			kubeClient := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(pool).
				WithObjects(pool, owner, cluster, ociCluster).Build()
			computeClient := mock_computemanagement.NewMockClient(gomock.NewController(t))
			gomock.InOrder(
				computeClient.EXPECT().GetInstancePool(gomock.Any(), core.GetInstancePoolRequest{InstancePoolId: pool.Spec.OCID}).
					Return(core.GetInstancePoolResponse{InstancePool: core.InstancePool{Id: pool.Spec.OCID, LifecycleState: tc.lifecycle}}, nil),
				computeClient.EXPECT().GetInstanceConfiguration(gomock.Any(), core.GetInstanceConfigurationRequest{InstanceConfigurationId: pool.Spec.InstanceConfiguration.InstanceConfigurationId}).
					Return(core.GetInstanceConfigurationResponse{}, context.DeadlineExceeded),
			)
			provider, err := scope.MockNewClientProvider(scope.MockOCIClients{ComputeManagementClient: computeClient})
			g.Expect(err).NotTo(HaveOccurred())
			r := &OCIMachinePoolReconciler{Client: kubeClient, Scheme: scheme, ClientProvider: provider, Region: scope.MockTestRegion, Recorder: record.NewFakeRecorder(10)}
			key := client.ObjectKeyFromObject(pool)
			_, err = r.Reconcile(ctx, reconcile.Request{NamespacedName: key})
			g.Expect(err).To(MatchError(context.DeadlineExceeded))

			stored := &infrav3exp.OCIMachinePool{}
			g.Expect(kubeClient.Get(ctx, key, stored)).To(Succeed())
			g.Expect(v1beta1conditions.Get(stored, infrav3exp.InstancePoolReadyCondition)).To(HaveField("Status", corev1.ConditionStatus(tc.wantReady)))
			g.Expect(conditions.Get(stored, string(infrav3exp.InstancePoolReadyCondition))).To(HaveField("Status", tc.wantReady))
			g.Expect(conditions.Get(stored, clusterv1.ReadyCondition)).To(HaveField("Status", tc.wantReady))
			g.Expect(v1beta1conditions.Get(stored, clusterv1.ReadyCondition)).To(HaveField("Status", corev1.ConditionStatus(tc.wantReady)))
			g.Expect(stored.Status.Ready).To(BeTrue())
		})
	}
}

func TestMachinePoolReconciliation(t *testing.T) {
	var (
		r        OCIMachinePoolReconciler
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
			objects:       []client.Object{getSecret(), getMachinePoolWithNoOwner()},
			expectedEvent: "OwnerRefNotSet",
		},
		{
			name:          "cluster does not exist",
			errorExpected: false,
			objects:       []client.Object{getSecret(), getOCIMachinePool(), getMachinePool()},
			expectedEvent: "ClusterDoesNotExist",
		},
		{
			name:             "paused cluster",
			errorExpected:    false,
			objects:          []client.Object{getSecret(), getOCIMachinePool(), getMachinePool(), getPausedCluster()},
			eventNotExpected: "ClusterDoesNotExist",
		},
		{
			name:          "ocicluster does not exist",
			errorExpected: false,
			objects:       []client.Object{getSecret(), getOCIMachinePool(), getMachinePool(), getCluster()},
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
			r = OCIMachinePoolReconciler{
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

func getMachinePoolWithNoOwner() *infrav3exp.OCIMachinePool {
	ociMachinePool := getOCIMachinePool()
	ociMachinePool.OwnerReferences = []metav1.OwnerReference{}
	return ociMachinePool
}

func getOCIMachinePool() *infrav3exp.OCIMachinePool {
	return &infrav3exp.OCIMachinePool{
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
		Spec: infrav3exp.OCIMachinePoolSpec{},
	}
}

func TestReconciliationFunction(t *testing.T) {
	var (
		r                       OCIMachinePoolReconciler
		mockCtrl                *gomock.Controller
		recorder                *record.FakeRecorder
		ociMachinePool          *infrav3exp.OCIMachinePool
		ms                      *scope.MachinePoolScope
		computeManagementClient *mock_computemanagement.MockClient
	)

	tags := make(map[string]string)
	tags[ociutil.CreatedBy] = ociutil.OCIClusterAPIProvider
	tags[ociutil.ClusterResourceIdentifier] = "resource_uid"
	definedTagsInterface := make(map[string]map[string]interface{})
	definedTags := map[string]map[string]string{
		"ns1": {
			"tag1": "foo",
			"tag2": "bar",
		},
		"ns2": {
			"tag1": "foo1",
			"tag2": "bar1",
		},
	}
	for ns, mapNs := range definedTags {
		mapValues := make(map[string]interface{})
		for k, v := range mapNs {
			mapValues[k] = v
		}
		definedTagsInterface[ns] = mapValues
	}
	setup := func(t *testing.T, g *WithT) {
		var err error
		mockCtrl = gomock.NewController(t)
		computeManagementClient = mock_computemanagement.NewMockClient(mockCtrl)
		machinePool := getMachinePool()
		ociMachinePool = getOCIMachinePool()
		client := fake.NewClientBuilder().WithStatusSubresource(&infrav3exp.OCIMachinePoolMachine{}).WithScheme(testScheme()).WithStatusSubresource(ociMachinePool).WithObjects(getSecret(), ociMachinePool, machinePool).Build()
		ociCluster := getOCIClusterWithOwner()
		ociCluster.Spec.DefinedTags = definedTags
		ms, err = scope.NewMachinePoolScope(scope.MachinePoolScopeParams{
			ComputeManagementClient: computeManagementClient,
			OCIClusterAccessor: scope.OCISelfManagedCluster{
				OCICluster: ociCluster,
			},
			Cluster:        getCluster(),
			Client:         client,
			OCIMachinePool: ociMachinePool,
			MachinePool:    machinePool,
		})

		recorder = record.NewFakeRecorder(2)
		r = OCIMachinePoolReconciler{
			Client:   client,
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
		testSpecificSetup       func(t *test, machinePoolScope *scope.MachinePoolScope, computeManagementClient *mock_computemanagement.MockClient)
		expectedFailureMessages []string
		createPoolMachines      []infrav3exp.OCIMachinePoolMachine
		deletePoolMachines      []clusterv1.Machine
		expectedRequeueAfter    time.Duration
		validate                func(g *WithT, t *test)
	}
	tests := []test{
		{
			name: "preserves readiness while waiting for infrastructure",
			testSpecificSetup: func(_ *test, poolScope *scope.MachinePoolScope, _ *mock_computemanagement.MockClient) {
				poolScope.Cluster.Status.Initialization.InfrastructureProvisioned = common.Bool(false)
				pool := poolScope.OCIMachinePool
				pool.Status.Ready = true
				v1beta1conditions.MarkTrue(pool, infrav3exp.InstancePoolReadyCondition)
				conditions.Set(pool, metav1.Condition{
					Type:   string(infrav3exp.InstancePoolReadyCondition),
					Status: metav1.ConditionTrue,
					Reason: clusterv1.ReadyReason,
				})
			},
			validate: func(g *WithT, _ *test) {
				g.Expect(ociMachinePool.Status.Ready).To(BeTrue())
				g.Expect(v1beta1conditions.IsTrue(ociMachinePool, infrav3exp.InstancePoolReadyCondition)).To(BeTrue())
				g.Expect(conditions.IsTrue(ociMachinePool, string(infrav3exp.InstancePoolReadyCondition))).To(BeTrue())
			},
		},
		{
			name:               "bootstrap data not ready",
			errorExpected:      false,
			conditionAssertion: []conditionAssertion{{infrav3exp.InstancePoolReadyCondition, corev1.ConditionFalse, clusterv1.ConditionSeverityInfo, infrastructurev1beta3.WaitingForBootstrapDataReason}},
			testSpecificSetup: func(t *test, machinePoolScope *scope.MachinePoolScope, computeManagementClient *mock_computemanagement.MockClient) {
			},
		},
		{
			name:          "instance pool create",
			errorExpected: false,
			conditionAssertion: []conditionAssertion{
				{infrav3exp.LaunchTemplateReadyCondition, corev1.ConditionTrue, "", ""},
				{infrav3exp.InstancePoolReadyCondition, corev1.ConditionFalse, clusterv1.ConditionSeverityInfo, infrav3exp.InstancePoolNotReadyReason},
			},
			expectedRequeueAfter: 10 * time.Second,
			testSpecificSetup: func(t *test, machinePoolScope *scope.MachinePoolScope, computeManagementClient *mock_computemanagement.MockClient) {
				ms.OCIMachinePool.Spec.InstanceConfiguration = infrav3exp.InstanceConfiguration{
					Shape:                   common.String("test-shape"),
					InstanceConfigurationId: common.String("test"),
				}
				ms.MachinePool.Spec.Template.Spec.Bootstrap.DataSecretName = common.String("bootstrap")
				computeManagementClient.EXPECT().GetInstanceConfiguration(gomock.Any(), gomock.Eq(core.GetInstanceConfigurationRequest{
					InstanceConfigurationId: common.String("test"),
				})).
					Return(core.GetInstanceConfigurationResponse{
						InstanceConfiguration: core.InstanceConfiguration{
							Id: common.String("test"),
							InstanceDetails: core.ComputeInstanceDetails{
								LaunchDetails: &core.InstanceConfigurationLaunchInstanceDetails{
									DefinedTags:   definedTagsInterface,
									FreeformTags:  tags,
									CompartmentId: common.String("test-compartment"),
									Shape:         common.String("test-shape"),
									CreateVnicDetails: &core.InstanceConfigurationCreateVnicDetails{
										DefinedTags:  definedTagsInterface,
										FreeformTags: tags,
										NsgIds:       []string{"worker-nsg-id"},
										SubnetId:     common.String("worker-subnet-id"),
									},
									SourceDetails: core.InstanceConfigurationInstanceSourceViaImageDetails{},
									Metadata:      map[string]string{"user_data": "dGVzdA=="},
								},
							},
						},
					}, nil)

				computeManagementClient.EXPECT().ListInstancePools(gomock.Any(), gomock.Any()).
					Return(core.ListInstancePoolsResponse{}, nil)
				computeManagementClient.EXPECT().CreateInstancePool(gomock.Any(), gomock.Any()).
					Return(core.CreateInstancePoolResponse{
						InstancePool: core.InstancePool{
							LifecycleState: core.InstancePoolLifecycleStateProvisioning,
							Id:             common.String("id"),
						},
					}, nil)
			},
			validate: func(g *WithT, t *test) {
				g.Expect(ms.OCIMachinePool.Spec.OCID).To(Equal(common.String("id")))
				g.Expect(ms.OCIMachinePool.Spec.ProviderID).To(Equal(common.String("oci://id")))
			},
		},
		{
			name:                 "instance pool running",
			errorExpected:        false,
			conditionAssertion:   []conditionAssertion{{infrav3exp.LaunchTemplateReadyCondition, corev1.ConditionTrue, "", ""}, {infrav3exp.InstancePoolReadyCondition, corev1.ConditionTrue, "", ""}},
			expectedRequeueAfter: 300 * time.Second,
			testSpecificSetup: func(t *test, machinePoolScope *scope.MachinePoolScope, computeManagementClient *mock_computemanagement.MockClient) {
				ms.OCIMachinePool.Spec.InstanceConfiguration = infrav3exp.InstanceConfiguration{
					Shape:                   common.String("test-shape"),
					InstanceConfigurationId: common.String("test"),
				}
				r.Client = interceptor.NewClient(fake.NewClientBuilder().WithStatusSubresource(&infrav3exp.OCIMachinePoolMachine{}).WithScheme(testScheme()).WithObjects(getSecret(), ociMachinePool).Build(), interceptor.Funcs{
					Create: func(ctx context.Context, client client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
						m := obj.(*infrav3exp.OCIMachinePoolMachine)
						t.createPoolMachines = append(t.createPoolMachines, *m)
						return client.Create(ctx, obj, opts...)
					},
				})
				ms.MachinePool.Spec.Template.Spec.Bootstrap.DataSecretName = common.String("bootstrap")
				ms.OCIMachinePool.Spec.OCID = common.String("pool-id")
				computeManagementClient.EXPECT().GetInstanceConfiguration(gomock.Any(), gomock.Eq(core.GetInstanceConfigurationRequest{
					InstanceConfigurationId: common.String("test"),
				})).
					Return(core.GetInstanceConfigurationResponse{
						InstanceConfiguration: core.InstanceConfiguration{
							Id: common.String("test"),
							InstanceDetails: core.ComputeInstanceDetails{
								LaunchDetails: &core.InstanceConfigurationLaunchInstanceDetails{
									DefinedTags:   definedTagsInterface,
									FreeformTags:  tags,
									CompartmentId: common.String("test-compartment"),
									Shape:         common.String("test-shape"),
									CreateVnicDetails: &core.InstanceConfigurationCreateVnicDetails{
										DefinedTags:  definedTagsInterface,
										FreeformTags: tags,
										NsgIds:       []string{"worker-nsg-id"},
										SubnetId:     common.String("worker-subnet-id"),
									},
									SourceDetails: core.InstanceConfigurationInstanceSourceViaImageDetails{},
									Metadata:      map[string]string{"user_data": "dGVzdA=="},
								},
							},
						},
					}, nil)

				computeManagementClient.EXPECT().GetInstancePool(gomock.Any(), gomock.Any()).
					Return(core.GetInstancePoolResponse{
						InstancePool: core.InstancePool{
							LifecycleState:          core.InstancePoolLifecycleStateRunning,
							Id:                      common.String("pool-id"),
							InstanceConfigurationId: common.String("test"),
							Size:                    common.Int(3),
						},
					}, nil)
				computeManagementClient.EXPECT().ListInstancePoolInstances(gomock.Any(), gomock.Any()).
					Return(core.ListInstancePoolInstancesResponse{
						Items: []core.InstanceSummary{{
							Id:          common.String("id-1"),
							State:       common.String("Running"),
							DisplayName: common.String("name-1"),
						}},
					}, nil)
				computeManagementClient.EXPECT().ListInstanceConfigurations(gomock.Any(), gomock.Any()).
					Return(core.ListInstanceConfigurationsResponse{}, nil)
			},
			validate: func(g *WithT, t *test) {
				g.Expect(len(t.createPoolMachines)).To(Equal(1))
				machine := t.createPoolMachines[0]
				g.Expect(machine.Spec.MachineType).To(Equal(infrav3exp.SelfManaged))
				g.Expect(*machine.Spec.InstanceName).To(Equal("name-1"))
				g.Expect(*machine.Spec.ProviderID).To(Equal("oci://id-1"))
				g.Expect(*machine.Spec.OCID).To(Equal("id-1"))
			},
		},
		{
			name:                 "instance pool running with externally managed replicas",
			errorExpected:        false,
			conditionAssertion:   []conditionAssertion{{infrav3exp.LaunchTemplateReadyCondition, corev1.ConditionTrue, "", ""}, {infrav3exp.InstancePoolReadyCondition, corev1.ConditionTrue, "", ""}},
			expectedRequeueAfter: 300 * time.Second,
			testSpecificSetup: func(t *test, machinePoolScope *scope.MachinePoolScope, computeManagementClient *mock_computemanagement.MockClient) {
				ms.OCIMachinePool.Spec.InstanceConfiguration = infrav3exp.InstanceConfiguration{
					Shape:                   common.String("test-shape"),
					InstanceConfigurationId: common.String("test"),
				}
				ms.MachinePool.Annotations = map[string]string{
					clusterv1beta1.ReplicasManagedByAnnotation: "",
				}
				r.Client = interceptor.NewClient(fake.NewClientBuilder().WithStatusSubresource(&infrav3exp.OCIMachinePoolMachine{}).WithScheme(testScheme()).WithObjects(getSecret(), ociMachinePool, ms.MachinePool).Build(), interceptor.Funcs{
					Create: func(ctx context.Context, client client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
						m := obj.(*infrav3exp.OCIMachinePoolMachine)
						t.createPoolMachines = append(t.createPoolMachines, *m)
						return client.Create(ctx, obj, opts...)
					},
				})
				ms.Client = r.Client
				ms.MachinePool.Spec.Template.Spec.Bootstrap.DataSecretName = common.String("bootstrap")
				ms.OCIMachinePool.Spec.OCID = common.String("pool-id")
				computeManagementClient.EXPECT().GetInstanceConfiguration(gomock.Any(), gomock.Eq(core.GetInstanceConfigurationRequest{
					InstanceConfigurationId: common.String("test"),
				})).
					Return(core.GetInstanceConfigurationResponse{
						InstanceConfiguration: core.InstanceConfiguration{
							Id: common.String("test"),
							InstanceDetails: core.ComputeInstanceDetails{
								LaunchDetails: &core.InstanceConfigurationLaunchInstanceDetails{
									DefinedTags:   definedTagsInterface,
									FreeformTags:  tags,
									CompartmentId: common.String("test-compartment"),
									Shape:         common.String("test-shape"),
									CreateVnicDetails: &core.InstanceConfigurationCreateVnicDetails{
										DefinedTags:  definedTagsInterface,
										FreeformTags: tags,
										NsgIds:       []string{"worker-nsg-id"},
										SubnetId:     common.String("worker-subnet-id"),
									},
									SourceDetails: core.InstanceConfigurationInstanceSourceViaImageDetails{},
									Metadata:      map[string]string{"user_data": "dGVzdA=="},
								},
							},
						},
					}, nil)

				computeManagementClient.EXPECT().GetInstancePool(gomock.Any(), gomock.Any()).
					Return(core.GetInstancePoolResponse{
						InstancePool: core.InstancePool{
							LifecycleState:          core.InstancePoolLifecycleStateRunning,
							Id:                      common.String("pool-id"),
							InstanceConfigurationId: common.String("test"),
							Size:                    common.Int(4),
						},
					}, nil)
				computeManagementClient.EXPECT().ListInstancePoolInstances(gomock.Any(), gomock.Any()).
					Return(core.ListInstancePoolInstancesResponse{
						Items: []core.InstanceSummary{{
							Id:          common.String("id-1"),
							State:       common.String("Running"),
							DisplayName: common.String("name-1"),
						}},
					}, nil)
				computeManagementClient.EXPECT().ListInstanceConfigurations(gomock.Any(), gomock.Any()).
					Return(core.ListInstanceConfigurationsResponse{}, nil)
			},
			validate: func(g *WithT, t *test) {
				g.Expect(len(t.createPoolMachines)).To(Equal(1))

				updatedMachinePool := &clusterv1.MachinePool{}
				err := ms.Client.Get(context.Background(), client.ObjectKey{Name: ms.MachinePool.Name, Namespace: ms.MachinePool.Namespace}, updatedMachinePool)
				g.Expect(err).To(BeNil())
				g.Expect(updatedMachinePool.Spec.Replicas).ToNot(BeNil())
				g.Expect(*updatedMachinePool.Spec.Replicas).To(Equal(int32(4)))
			},
		},
		{
			name:                 "delete unwanted machinepool machine",
			errorExpected:        false,
			conditionAssertion:   []conditionAssertion{{infrav3exp.LaunchTemplateReadyCondition, corev1.ConditionTrue, "", ""}, {infrav3exp.InstancePoolReadyCondition, corev1.ConditionTrue, "", ""}},
			expectedRequeueAfter: 300 * time.Second,
			testSpecificSetup: func(t *test, machinePoolScope *scope.MachinePoolScope, computeManagementClient *mock_computemanagement.MockClient) {
				ms.OCIMachinePool.Spec.InstanceConfiguration = infrav3exp.InstanceConfiguration{
					Shape:                   common.String("test-shape"),
					InstanceConfigurationId: common.String("test"),
				}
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
				ms.MachinePool.Spec.Template.Spec.Bootstrap.DataSecretName = common.String("bootstrap")
				ms.OCIMachinePool.Spec.OCID = common.String("pool-id")
				computeManagementClient.EXPECT().GetInstanceConfiguration(gomock.Any(), gomock.Eq(core.GetInstanceConfigurationRequest{
					InstanceConfigurationId: common.String("test"),
				})).
					Return(core.GetInstanceConfigurationResponse{
						InstanceConfiguration: core.InstanceConfiguration{
							Id: common.String("test"),
							InstanceDetails: core.ComputeInstanceDetails{
								LaunchDetails: &core.InstanceConfigurationLaunchInstanceDetails{
									DefinedTags:   definedTagsInterface,
									FreeformTags:  tags,
									CompartmentId: common.String("test-compartment"),
									Shape:         common.String("test-shape"),
									CreateVnicDetails: &core.InstanceConfigurationCreateVnicDetails{
										DefinedTags:  definedTagsInterface,
										FreeformTags: tags,
										NsgIds:       []string{"worker-nsg-id"},
										SubnetId:     common.String("worker-subnet-id"),
									},
									SourceDetails: core.InstanceConfigurationInstanceSourceViaImageDetails{},
									Metadata:      map[string]string{"user_data": "dGVzdA=="},
								},
							},
						},
					}, nil)

				computeManagementClient.EXPECT().GetInstancePool(gomock.Any(), gomock.Any()).
					Return(core.GetInstancePoolResponse{
						InstancePool: core.InstancePool{
							LifecycleState:          core.InstancePoolLifecycleStateRunning,
							Id:                      common.String("pool-id"),
							InstanceConfigurationId: common.String("test"),
							Size:                    common.Int(3),
						},
					}, nil)
				computeManagementClient.EXPECT().ListInstancePoolInstances(gomock.Any(), gomock.Any()).
					Return(core.ListInstancePoolInstancesResponse{
						Items: []core.InstanceSummary{{
							Id:          common.String("id-1"),
							State:       common.String("Running"),
							DisplayName: common.String("name-1"),
						}},
					}, nil)
				computeManagementClient.EXPECT().ListInstanceConfigurations(gomock.Any(), gomock.Any()).
					Return(core.ListInstanceConfigurationsResponse{}, nil)
			},
			validate: func(g *WithT, t *test) {
				g.Expect(len(t.createPoolMachines)).To(Equal(1))
				machine := t.createPoolMachines[0]
				g.Expect(machine.Spec.MachineType).To(Equal(infrav3exp.SelfManaged))
				g.Expect(*machine.Spec.InstanceName).To(Equal("name-1"))
				g.Expect(*machine.Spec.ProviderID).To(Equal("oci://id-1"))
				g.Expect(*machine.Spec.OCID).To(Equal("id-1"))

				g.Expect(len(t.deletePoolMachines)).To(Equal(1))
				deleteMachine := t.deletePoolMachines[0]
				g.Expect(deleteMachine.Name).To(Equal("test"))
			},
		},
		{
			name:               "instance pool failed",
			errorExpected:      true,
			conditionAssertion: []conditionAssertion{{infrav3exp.LaunchTemplateReadyCondition, corev1.ConditionTrue, "", ""}, {infrav3exp.InstancePoolReadyCondition, corev1.ConditionFalse, clusterv1.ConditionSeverityError, infrav3exp.InstancePoolProvisionFailedReason}},
			testSpecificSetup: func(t *test, machinePoolScope *scope.MachinePoolScope, computeManagementClient *mock_computemanagement.MockClient) {
				ms.OCIMachinePool.Spec.InstanceConfiguration = infrav3exp.InstanceConfiguration{
					Shape:                   common.String("test-shape"),
					InstanceConfigurationId: common.String("test"),
				}
				ms.MachinePool.Spec.Template.Spec.Bootstrap.DataSecretName = common.String("bootstrap")
				ms.OCIMachinePool.Spec.OCID = common.String("pool-id")
				computeManagementClient.EXPECT().GetInstanceConfiguration(gomock.Any(), gomock.Eq(core.GetInstanceConfigurationRequest{
					InstanceConfigurationId: common.String("test"),
				})).
					Return(core.GetInstanceConfigurationResponse{
						InstanceConfiguration: core.InstanceConfiguration{
							Id: common.String("test"),
							InstanceDetails: core.ComputeInstanceDetails{
								LaunchDetails: &core.InstanceConfigurationLaunchInstanceDetails{
									DefinedTags:   definedTagsInterface,
									FreeformTags:  tags,
									CompartmentId: common.String("test-compartment"),
									Shape:         common.String("test-shape"),
									CreateVnicDetails: &core.InstanceConfigurationCreateVnicDetails{
										DefinedTags:  definedTagsInterface,
										FreeformTags: tags,
										NsgIds:       []string{"worker-nsg-id"},
										SubnetId:     common.String("worker-subnet-id"),
									},
									SourceDetails: core.InstanceConfigurationInstanceSourceViaImageDetails{},
									Metadata:      map[string]string{"user_data": "dGVzdA=="},
								},
							},
						},
					}, nil)

				computeManagementClient.EXPECT().GetInstancePool(gomock.Any(), gomock.Any()).
					Return(core.GetInstancePoolResponse{
						InstancePool: core.InstancePool{
							LifecycleState:          core.InstancePoolLifecycleStateTerminated,
							Id:                      common.String("pool-id"),
							InstanceConfigurationId: common.String("test"),
							Size:                    common.Int(3),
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
			tc.testSpecificSetup(&tc, ms, computeManagementClient)
			ctx := context.Background()
			result, err := r.reconcileNormal(ctx, log.FromContext(ctx), ms)
			if len(tc.conditionAssertion) > 0 {
				expectMachinePoolConditions(g, ociMachinePool, tc.conditionAssertion)
			}
			if tc.errorExpected {
				g.Expect(err).To(Not(BeNil()))
			} else {
				g.Expect(err).To(BeNil())
			}
			g.Expect(result.RequeueAfter).To(Equal(tc.expectedRequeueAfter))
			if tc.expectedEvent != "" {
				g.Eventually(recorder.Events).Should(Receive(ContainSubstring(tc.expectedEvent)))
			}
			if len(tc.expectedFailureMessages) > 0 {
				g.Expect(tc.expectedFailureMessages).To(Equal(ms.OCIMachinePool.Status.Deprecated.V1Beta1.FailureMessage))
			}
			if tc.validate != nil {
				tc.validate(g, &tc)
			}
		})
	}
}

func TestDeleteeconciliationFunction(t *testing.T) {
	var (
		r                       OCIMachinePoolReconciler
		mockCtrl                *gomock.Controller
		recorder                *record.FakeRecorder
		ociMachinePool          *infrav3exp.OCIMachinePool
		ms                      *scope.MachinePoolScope
		computeManagementClient *mock_computemanagement.MockClient
	)

	tags := make(map[string]string)
	tags[ociutil.CreatedBy] = ociutil.OCIClusterAPIProvider
	tags[ociutil.ClusterResourceIdentifier] = "resource_uid"
	definedTagsInterface := make(map[string]map[string]interface{})
	definedTags := map[string]map[string]string{
		"ns1": {
			"tag1": "foo",
			"tag2": "bar",
		},
		"ns2": {
			"tag1": "foo1",
			"tag2": "bar1",
		},
	}
	for ns, mapNs := range definedTags {
		mapValues := make(map[string]interface{})
		for k, v := range mapNs {
			mapValues[k] = v
		}
		definedTagsInterface[ns] = mapValues
	}
	setup := func(t *testing.T, g *WithT) {
		var err error
		mockCtrl = gomock.NewController(t)
		computeManagementClient = mock_computemanagement.NewMockClient(mockCtrl)
		machinePool := getMachinePool()
		ociMachinePool = getOCIMachinePool()
		client := fake.NewClientBuilder().WithStatusSubresource(&infrav3exp.OCIMachinePoolMachine{}).WithScheme(testScheme()).WithObjects(getSecret(), ociMachinePool).Build()
		ociCluster := getOCIClusterWithOwner()
		ms, err = scope.NewMachinePoolScope(scope.MachinePoolScopeParams{
			ComputeManagementClient: computeManagementClient,
			OCIClusterAccessor: scope.OCISelfManagedCluster{
				OCICluster: ociCluster,
			},
			Cluster:        getCluster(),
			Client:         client,
			OCIMachinePool: ociMachinePool,
			MachinePool:    machinePool,
		})

		recorder = record.NewFakeRecorder(2)
		r = OCIMachinePoolReconciler{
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
		testSpecificSetup       func(machinePoolScope *scope.MachinePoolScope, computeManagementClient *mock_computemanagement.MockClient)
		expectedFailureMessages []string
	}{
		{
			name:               "instance pool running",
			errorExpected:      false,
			conditionAssertion: []conditionAssertion{},
			testSpecificSetup: func(machinePoolScope *scope.MachinePoolScope, computeManagementClient *mock_computemanagement.MockClient) {
				ms.OCIMachinePool.Spec.InstanceConfiguration = infrav3exp.InstanceConfiguration{
					Shape:                   common.String("test-shape"),
					InstanceConfigurationId: common.String("test"),
				}
				ms.OCIMachinePool.Spec.OCID = common.String("pool-id")
				computeManagementClient.EXPECT().GetInstancePool(gomock.Any(), gomock.Any()).
					Return(core.GetInstancePoolResponse{
						InstancePool: core.InstancePool{
							LifecycleState:          core.InstancePoolLifecycleStateRunning,
							Id:                      common.String("pool-id"),
							InstanceConfigurationId: common.String("test"),
							Size:                    common.Int(3),
						},
					}, nil)
				computeManagementClient.EXPECT().TerminateInstancePool(gomock.Any(), gomock.Any()).
					Return(core.TerminateInstancePoolResponse{}, nil)
			},
		},
		{
			name:               "instance pool terminated",
			errorExpected:      false,
			conditionAssertion: []conditionAssertion{{infrav3exp.InstancePoolReadyCondition, corev1.ConditionFalse, clusterv1.ConditionSeverityWarning, infrav3exp.InstancePoolDeletionInProgress}},
			testSpecificSetup: func(machinePoolScope *scope.MachinePoolScope, computeManagementClient *mock_computemanagement.MockClient) {
				ms.OCIMachinePool.Spec.InstanceConfiguration = infrav3exp.InstanceConfiguration{
					Shape:                   common.String("test-shape"),
					InstanceConfigurationId: common.String("test"),
				}
				ms.OCIMachinePool.Spec.OCID = common.String("pool-id")
				computeManagementClient.EXPECT().GetInstancePool(gomock.Any(), gomock.Any()).
					Return(core.GetInstancePoolResponse{
						InstancePool: core.InstancePool{
							LifecycleState:          core.InstancePoolLifecycleStateTerminated,
							Id:                      common.String("pool-id"),
							InstanceConfigurationId: common.String("test"),
							Size:                    common.Int(3),
						},
					}, nil)
				computeManagementClient.EXPECT().ListInstanceConfigurations(gomock.Any(), gomock.Any()).
					Return(core.ListInstanceConfigurationsResponse{}, nil)
				computeManagementClient.EXPECT().GetInstanceConfiguration(gomock.Any(), gomock.Eq(core.GetInstanceConfigurationRequest{
					InstanceConfigurationId: common.String("test"),
				})).
					Return(core.GetInstanceConfigurationResponse{
						InstanceConfiguration: core.InstanceConfiguration{
							Id: common.String("test"),
						},
					}, nil)
				computeManagementClient.EXPECT().DeleteInstanceConfiguration(gomock.Any(), gomock.Eq(core.DeleteInstanceConfigurationRequest{
					InstanceConfigurationId: common.String("test"),
				})).
					Return(core.DeleteInstanceConfigurationResponse{}, nil)
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			defer teardown(t, g)
			setup(t, g)
			tc.testSpecificSetup(ms, computeManagementClient)
			ctx := context.Background()
			_, err := r.reconcileDelete(ctx, ms)
			if len(tc.conditionAssertion) > 0 {
				expectMachinePoolConditions(g, ociMachinePool, tc.conditionAssertion)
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
				g.Expect(tc.expectedFailureMessages).To(Equal(ms.OCIMachinePool.Status.Deprecated.V1Beta1.FailureMessage))
			}
		})
	}
}

func getOCIClusterWithOwner() *infrastructurev1beta3.OCICluster {
	ociCluster := getOCIClusterWithNoOwner()
	ociCluster.OwnerReferences = []metav1.OwnerReference{
		{
			Name:       "test-cluster",
			Kind:       "Cluster",
			APIVersion: clusterv1.GroupVersion.String(),
		},
	}
	return ociCluster
}

func getOCIClusterWithNoOwner() *infrastructurev1beta3.OCICluster {
	ociCluster := &infrastructurev1beta3.OCICluster{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-cluster",
			Namespace: "test",
		},
		Spec: infrastructurev1beta3.OCIClusterSpec{
			CompartmentId: "test-compartment",
			ControlPlaneEndpoint: clusterv1beta1.APIEndpoint{
				Port: 6443,
			},
			OCIResourceIdentifier: "resource_uid",
			NetworkSpec: infrastructurev1beta3.NetworkSpec{
				Vcn: infrastructurev1beta3.VCN{
					ID: common.String("vcn-id"),
					Subnets: []*infrastructurev1beta3.Subnet{
						{
							Role: infrastructurev1beta3.ControlPlaneEndpointRole,
							ID:   common.String("subnet-id"),
							Type: infrastructurev1beta3.Private,
							Name: "worker-subnet",
						},
						{
							Role: infrastructurev1beta3.WorkerRole,
							ID:   common.String("worker-subnet-id"),
							Type: infrastructurev1beta3.Private,
							Name: "worker-subnet",
						},
					},
					NetworkSecurityGroup: infrastructurev1beta3.NetworkSecurityGroup{
						List: []*infrastructurev1beta3.NSG{
							{
								Role: infrastructurev1beta3.ControlPlaneEndpointRole,
								ID:   common.String("nsg-id"),
								Name: "worker-nsg",
							},
							{
								Role: infrastructurev1beta3.WorkerRole,
								ID:   common.String("worker-nsg-id"),
								Name: "worker-nsg",
							},
						},
					},
				},
			},
			AvailabilityDomains: map[string]infrastructurev1beta3.OCIAvailabilityDomain{
				"ad-1": {
					Name:         "ad-1",
					FaultDomains: []string{"fd-5", "fd-6"},
				},
			},
		},
	}
	ociCluster.OwnerReferences = []metav1.OwnerReference{}
	return ociCluster
}

func expectMachinePoolConditions(g *WithT, m *infrav3exp.OCIMachinePool, expected []conditionAssertion) {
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

type conditionAssertion struct {
	conditionType clusterv1.ConditionType
	status        corev1.ConditionStatus
	severity      clusterv1.ConditionSeverity
	reason        string
}

func getSecret() *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "bootstrap",
			Namespace: "test",
		},
		Data: map[string][]byte{
			"value": []byte("test"),
		},
	}
}
