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
	"context"
	"testing"

	"github.com/golang/mock/gomock"
	. "github.com/onsi/gomega"
	infrastructurev1beta2 "github.com/oracle/cluster-api-provider-oci/api/v1beta2"
	"github.com/oracle/cluster-api-provider-oci/cloud/scope"
	mock_scope "github.com/oracle/cluster-api-provider-oci/cloud/scope/mocks"
	"github.com/oracle/cluster-api-provider-oci/cloud/services/identity/mock_identity"
	"github.com/oracle/cluster-api-provider-oci/cloud/services/loadbalancer/mock_lb"
	"github.com/oracle/cluster-api-provider-oci/cloud/services/vcn/mock_vcn"
	"github.com/oracle/oci-go-sdk/v65/common"
	"github.com/oracle/oci-go-sdk/v65/core"
	"github.com/oracle/oci-go-sdk/v65/identity"
	"github.com/oracle/oci-go-sdk/v65/loadbalancer"
	"github.com/pkg/errors"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	v1beta1conditions "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions"
	v1beta2conditions "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions/v1beta2"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

var (
	MockTestRegion = "us-austin-1"
)

func TestOCIClusterReconciler_Reconcile(t *testing.T) {
	var (
		r        OCIClusterReconciler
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
		name          string
		objects       []client.Object
		expectedEvent string
	}{
		{
			name:    "cluster does not exist",
			objects: []client.Object{getSecret()},
		},
		{
			name:          "no owner reference",
			objects:       []client.Object{getSecret(), getOciClusterWithNoOwner()},
			expectedEvent: "OwnerRefNotSet",
		},
		{
			name:          "cluster is paused",
			objects:       []client.Object{getSecret(), getOCIClusterWithOwner(), getPausedInfraCluster()},
			expectedEvent: "ClusterPaused",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			defer teardown(t, g)
			setup(t, g)

			client := fake.NewClientBuilder().WithObjects(tc.objects...).WithStatusSubresource(tc.objects...).Build()
			r = OCIClusterReconciler{
				Client:   client,
				Scheme:   runtime.NewScheme(),
				Recorder: recorder,
				Region:   MockTestRegion,
			}
			req = reconcile.Request{
				NamespacedName: types.NamespacedName{
					Namespace: "test",
					Name:      "test-cluster",
				},
			}

			_, err := r.Reconcile(context.Background(), req)
			g.Expect(err).To(BeNil())

			if tc.expectedEvent != "" {
				g.Eventually(recorder.Events).Should(Receive(ContainSubstring(tc.expectedEvent)))
			}
		})
	}
}

func TestOCIClusterReconciler_RepeatedErrorsDoNotChangeStatus(t *testing.T) {
	g := NewWithT(t)
	ctx := context.Background()
	mockCtrl := gomock.NewController(t)
	vcnClient := mock_vcn.NewMockClient(mockCtrl)
	identityClient := mock_identity.NewMockClient(mockCtrl)
	identityClient.EXPECT().ListRegions(gomock.Any()).Return(identity.ListRegionsResponse{
		Items: []identity.Region{{Name: common.String(scope.MockTestRegion), Key: common.String("LXN")}},
	}, nil).Times(2)
	clientProvider, err := scope.MockNewClientProvider(scope.MockOCIClients{
		VCNClient: vcnClient, IdentityClient: identityClient,
	})
	g.Expect(err).NotTo(HaveOccurred())
	ociCluster := getOCIClusterWithOwner()
	ociCluster.Spec.Region = scope.MockTestRegion
	ociCluster.Spec.NetworkSpec.Vcn.ID = common.String("existing-vcn")
	kubeClient := fake.NewClientBuilder().WithObjects(getCluster(), ociCluster).
		WithStatusSubresource(ociCluster).Build()
	r := &OCIClusterReconciler{
		Client: kubeClient, ClientProvider: clientProvider, Region: scope.MockTestRegion,
		Recorder: record.NewFakeRecorder(20),
	}
	key := client.ObjectKeyFromObject(ociCluster)
	var resourceVersion string
	for _, requestID := range []string{"first-request", "second-request"} {
		ociError := errors.Errorf("NotAuthorizedOrNotFound: Opc request id: %s", requestID)
		vcnClient.EXPECT().GetVcn(gomock.Any(), core.GetVcnRequest{
			VcnId: common.String("existing-vcn"),
		}).Return(core.GetVcnResponse{}, ociError)
		_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: key})
		g.Expect(errors.Is(err, ociError)).To(BeTrue(), "the full error must still be returned for logging and backoff")
		g.Expect(err.Error()).To(ContainSubstring(requestID))
		stored := &infrastructurev1beta2.OCICluster{}
		g.Expect(kubeClient.Get(ctx, key, stored)).To(Succeed())
		condition := v1beta2conditions.Get(stored, clusterv1.ReadyCondition)
		g.Expect(condition).NotTo(BeNil())
		g.Expect(condition.Status).To(Equal(metav1.ConditionFalse))
		g.Expect(condition.Reason).To(Equal("IssuesReported"))
		g.Expect(condition.Message).NotTo(ContainSubstring(requestID))
		g.Expect(v1beta2conditions.Get(stored, string(infrastructurev1beta2.ClusterReadyCondition)).Reason).To(Equal(infrastructurev1beta2.VcnReconciliationFailedReason))
		g.Expect(v1beta1conditions.IsFalse(stored, infrastructurev1beta2.ClusterReadyCondition)).To(BeTrue())
		if resourceVersion != "" {
			g.Expect(stored.ResourceVersion).To(Equal(resourceVersion), "an equivalent failure must not trigger another object update")
		}
		resourceVersion = stored.ResourceVersion
	}
}

func TestClusterIdentityNamespaceLookupErrorPreservesReadiness(t *testing.T) {
	type clusterWithConditions interface {
		client.Object
		v1beta1conditions.Setter
		v1beta2conditions.Setter
	}
	ctx := context.Background()
	selfManaged := getOCIClusterWithOwner()
	managed := getOCIManagedClusterWithOwner()
	ref := &corev1.ObjectReference{Name: "identity"}
	selfManaged.Spec.IdentityRef = ref
	managed.Spec.IdentityRef = ref
	selfManaged.Status.Ready = true
	managed.Status.Ready = true
	for _, tc := range []struct {
		kind       string
		object     clusterWithConditions
		legacyOnly bool
	}{
		{kind: "OCICluster", object: selfManaged},
		{kind: "OCIManagedCluster", object: managed},
		{kind: "OCICluster", object: selfManaged.DeepCopy(), legacyOnly: true},
		{kind: "OCIManagedCluster", object: managed.DeepCopy(), legacyOnly: true},
	} {
		name := tc.kind
		if tc.legacyOnly {
			name += "/legacy not ready"
		}
		t.Run(name, func(t *testing.T) {
			g := NewWithT(t)
			owner := getCluster()
			owner.Spec.InfrastructureRef.Kind = tc.kind
			owner.Spec.InfrastructureRef.Name = tc.object.GetName()
			identity := &infrastructurev1beta2.OCIClusterIdentity{
				ObjectMeta: metav1.ObjectMeta{Name: ref.Name, Namespace: tc.object.GetNamespace()},
				Spec: infrastructurev1beta2.OCIClusterIdentitySpec{
					AllowedNamespaces: &infrastructurev1beta2.AllowedNamespaces{
						Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"team": "workload"}},
					},
				},
			}
			for _, conditionType := range []clusterv1beta1.ConditionType{infrastructurev1beta2.ClusterReadyCondition, clusterv1beta1.ReadyCondition} {
				if tc.legacyOnly {
					v1beta1conditions.MarkFalse(tc.object, conditionType, infrastructurev1beta2.VcnReconciliationFailedReason, clusterv1beta1.ConditionSeverityError, "")
					continue
				}
				v1beta1conditions.MarkTrue(tc.object, conditionType)
				v1beta2conditions.Set(tc.object, metav1.Condition{Type: string(conditionType), Status: metav1.ConditionTrue, Reason: clusterv1.ReadyReason})
			}
			lookupErr := apierrors.NewTimeoutError("temporary error listing namespaces", 1)
			kubeClient := fake.NewClientBuilder().WithObjects(owner, tc.object, identity).
				WithStatusSubresource(tc.object).WithInterceptorFuncs(interceptor.Funcs{
				List: func(_ context.Context, _ client.WithWatch, list client.ObjectList, _ ...client.ListOption) error {
					g.Expect(list).To(BeAssignableToTypeOf(&corev1.NamespaceList{}))
					return lookupErr
				},
			}).Build()
			recorder := record.NewFakeRecorder(10)
			key := client.ObjectKeyFromObject(tc.object)
			req := reconcile.Request{NamespacedName: key}
			var err error
			switch tc.object.(type) {
			case *infrastructurev1beta2.OCICluster:
				_, err = (&OCIClusterReconciler{Client: kubeClient, Recorder: recorder}).Reconcile(ctx, req)
			case *infrastructurev1beta2.OCIManagedCluster:
				_, err = (&OCIManagedClusterReconciler{Client: kubeClient, Recorder: recorder}).Reconcile(ctx, req)
			}
			g.Expect(kubeClient.Get(ctx, key, tc.object)).To(Succeed())
			if tc.legacyOnly {
				g.Expect(v1beta1conditions.IsFalse(tc.object, clusterv1beta1.ReadyCondition)).To(BeTrue())
				g.Expect(tc.object.GetV1Beta2Conditions()).To(BeEmpty(), "a partial modern list hides legacy Ready from CAPI")
			} else {
				g.Expect(v1beta2conditions.IsTrue(tc.object, clusterv1.ReadyCondition)).To(BeTrue())
				g.Expect(v1beta1conditions.IsTrue(tc.object, clusterv1beta1.ReadyCondition)).To(BeTrue())
			}
			g.Expect(errors.Is(err, lookupErr)).To(BeTrue(), "the original lookup error must reach the reconciler")
		})
	}
}

func TestOCIClusterReconciler_QueuedDeletionContinuesAfterExternalAnnotation(t *testing.T) {
	g := NewWithT(t)
	ctx := context.Background()
	infra := getOCIClusterWithOwner()
	infra.Finalizers = []string{infrastructurev1beta2.ClusterFinalizer}
	infra.Spec.NetworkSpec.SkipNetworkManagement = true
	infra.Spec.NetworkSpec.APIServerLB.LoadBalancerType = infrastructurev1beta2.LoadBalancerTypeLB
	cluster := getCluster()
	cluster.Spec.InfrastructureRef.Kind = "OCICluster"
	cluster.Spec.InfrastructureRef.Name = infra.Name
	kubeClient := fake.NewClientBuilder().WithObjects(cluster, infra).WithStatusSubresource(infra).Build()
	lbClient := mock_lb.NewMockLoadBalancerClient(gomock.NewController(t))
	lookupErr := errors.New("temporary OCI load balancer lookup failure")
	gomock.InOrder(
		lbClient.EXPECT().ListLoadBalancers(gomock.Any(), gomock.Any()).Return(loadbalancer.ListLoadBalancersResponse{}, lookupErr),
		lbClient.EXPECT().ListLoadBalancers(gomock.Any(), gomock.Any()).Return(loadbalancer.ListLoadBalancersResponse{}, nil),
	)
	provider, err := scope.MockNewClientProvider(scope.MockOCIClients{LoadBalancerClient: lbClient})
	g.Expect(err).NotTo(HaveOccurred())
	r := &OCIClusterReconciler{Client: kubeClient, ClientProvider: provider, Region: scope.MockTestRegion, Recorder: record.NewFakeRecorder(10)}
	key := client.ObjectKeyFromObject(infra)
	req := reconcile.Request{NamespacedName: key}

	g.Expect(kubeClient.Delete(ctx, infra)).To(Succeed())
	_, err = r.Reconcile(ctx, req)
	g.Expect(errors.Is(err, lookupErr)).To(BeTrue())

	g.Expect(kubeClient.Get(ctx, key, infra)).To(Succeed())
	before := infra.DeepCopy()
	infra.Annotations = map[string]string{clusterv1.ManagedByAnnotation: "external"}
	g.Expect(kubeClient.Patch(ctx, infra, client.MergeFrom(before))).To(Succeed())
	_, err = r.Reconcile(ctx, req)
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(apierrors.IsNotFound(kubeClient.Get(ctx, key, infra))).To(BeTrue())
}

func TestOCIClusterReconciler_reconcile(t *testing.T) {
	var (
		r          OCIClusterReconciler
		mockCtrl   *gomock.Controller
		recorder   *record.FakeRecorder
		ociCluster *infrastructurev1beta2.OCICluster
		cs         *mock_scope.MockClusterScopeClient
	)

	setup := func(t *testing.T, g *WithT) {
		mockCtrl = gomock.NewController(t)
		cs = mock_scope.NewMockClusterScopeClient(mockCtrl)
		ociCluster = &infrastructurev1beta2.OCICluster{
			TypeMeta:   metav1.TypeMeta{},
			ObjectMeta: metav1.ObjectMeta{},
			Spec:       infrastructurev1beta2.OCIClusterSpec{},
			Status:     infrastructurev1beta2.OCIClusterStatus{},
		}
		recorder = record.NewFakeRecorder(20)
		client := fake.NewClientBuilder().WithObjects(getSecret()).Build()
		r = OCIClusterReconciler{
			Client:   client,
			Scheme:   runtime.NewScheme(),
			Recorder: recorder,
			Region:   MockTestRegion,
		}
	}
	teardown := func(t *testing.T, g *WithT) {
		mockCtrl.Finish()
	}
	tests := []struct {
		name               string
		errorExpected      bool
		expectedEvent      string
		eventNotExpected   string
		conditionAssertion conditionAssertion
		testSpecificSetup  func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster)
	}{
		{
			name:               "all success",
			expectedEvent:      infrastructurev1beta2.DRGRPCAttachmentEventReady,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionTrue, "", ""},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().SetRegionCode(context.Background()).Return(nil)
				cs.EXPECT().ReconcileDRG(context.Background()).Return(nil)
				cs.EXPECT().ReconcileVCN(context.Background()).Return(nil)
				cs.EXPECT().ReconcileInternetGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileNatGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileServiceGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileNSG(context.Background()).Return(nil)
				cs.EXPECT().ReconcileRouteTable(context.Background()).Return(nil)
				cs.EXPECT().ReconcileSubnet(context.Background()).Return(nil)
				cs.EXPECT().ReconcileDRGVCNAttachment(context.Background()).Return(nil)
				cs.EXPECT().ReconcileDRGRPCAttachment(context.Background()).Return(nil)
				cs.EXPECT().ReconcileFailureDomains(context.Background()).Return(nil)
				cs.EXPECT().ReconcileApiServerNLB(context.Background()).Return(nil)
			},
		},
		{
			name:               "drg reconciliation failure",
			expectedEvent:      "ReconcileError",
			eventNotExpected:   infrastructurev1beta2.DrgEventReady,
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.DrgReconciliationFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().SetRegionCode(context.Background()).Return(nil)
				cs.EXPECT().ReconcileDRG(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "vcn reconciliation failure",
			expectedEvent:      "ReconcileError",
			eventNotExpected:   infrastructurev1beta2.VcnEventReady,
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.VcnReconciliationFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().SetRegionCode(context.Background()).Return(nil)
				cs.EXPECT().ReconcileDRG(context.Background()).Return(nil)
				cs.EXPECT().ReconcileVCN(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "internet gateway reconciliation failure",
			expectedEvent:      "ReconcileError",
			eventNotExpected:   infrastructurev1beta2.InternetGatewayEventReady,
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.InternetGatewayReconciliationFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().SetRegionCode(context.Background()).Return(nil)
				cs.EXPECT().ReconcileDRG(context.Background()).Return(nil)
				cs.EXPECT().ReconcileVCN(context.Background()).Return(nil)
				cs.EXPECT().ReconcileInternetGateway(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "nat gateway reconciliation failure",
			expectedEvent:      "ReconcileError",
			eventNotExpected:   infrastructurev1beta2.NatEventReady,
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.NatGatewayReconciliationFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().SetRegionCode(context.Background()).Return(nil)
				cs.EXPECT().ReconcileDRG(context.Background()).Return(nil)
				cs.EXPECT().ReconcileVCN(context.Background()).Return(nil)
				cs.EXPECT().ReconcileInternetGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileNatGateway(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "service gateway reconciliation failure",
			expectedEvent:      "ReconcileError",
			eventNotExpected:   infrastructurev1beta2.ServiceGatewayEventReady,
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.ServiceGatewayReconciliationFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().SetRegionCode(context.Background()).Return(nil)
				cs.EXPECT().ReconcileDRG(context.Background()).Return(nil)
				cs.EXPECT().ReconcileVCN(context.Background()).Return(nil)
				cs.EXPECT().ReconcileInternetGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileNatGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileServiceGateway(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "nsg reconciliation failure",
			expectedEvent:      "ReconcileError",
			eventNotExpected:   infrastructurev1beta2.NetworkSecurityEventReady,
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.NSGReconciliationFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().SetRegionCode(context.Background()).Return(nil)
				cs.EXPECT().ReconcileDRG(context.Background()).Return(nil)
				cs.EXPECT().ReconcileVCN(context.Background()).Return(nil)
				cs.EXPECT().ReconcileInternetGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileNatGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileServiceGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileNSG(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "route table reconciliation failure",
			expectedEvent:      "ReconcileError",
			eventNotExpected:   infrastructurev1beta2.RouteTableEventReady,
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.RouteTableReconciliationFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().SetRegionCode(context.Background()).Return(nil)
				cs.EXPECT().ReconcileDRG(context.Background()).Return(nil)
				cs.EXPECT().ReconcileVCN(context.Background()).Return(nil)
				cs.EXPECT().ReconcileInternetGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileNatGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileServiceGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileNSG(context.Background()).Return(nil)
				cs.EXPECT().ReconcileRouteTable(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "subnet reconciliation failure",
			expectedEvent:      "ReconcileError",
			eventNotExpected:   infrastructurev1beta2.SubnetEventReady,
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.SubnetReconciliationFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().SetRegionCode(context.Background()).Return(nil)
				cs.EXPECT().ReconcileDRG(context.Background()).Return(nil)
				cs.EXPECT().ReconcileVCN(context.Background()).Return(nil)
				cs.EXPECT().ReconcileInternetGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileNatGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileServiceGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileNSG(context.Background()).Return(nil)
				cs.EXPECT().ReconcileRouteTable(context.Background()).Return(nil)
				cs.EXPECT().ReconcileSubnet(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "api server lb reconciliation failure",
			expectedEvent:      "ReconcileError",
			eventNotExpected:   infrastructurev1beta2.ApiServerLoadBalancerEventReady,
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.APIServerLoadBalancerFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().SetRegionCode(context.Background()).Return(nil)
				cs.EXPECT().ReconcileDRG(context.Background()).Return(nil)
				cs.EXPECT().ReconcileVCN(context.Background()).Return(nil)
				cs.EXPECT().ReconcileInternetGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileNatGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileServiceGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileNSG(context.Background()).Return(nil)
				cs.EXPECT().ReconcileRouteTable(context.Background()).Return(nil)
				cs.EXPECT().ReconcileSubnet(context.Background()).Return(nil)
				cs.EXPECT().ReconcileDRGVCNAttachment(context.Background()).Return(nil)
				cs.EXPECT().ReconcileDRGRPCAttachment(context.Background()).Return(nil)
				cs.EXPECT().ReconcileFailureDomains(context.Background()).Return(nil)
				cs.EXPECT().ReconcileApiServerNLB(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "failure domain reconciliation failure",
			expectedEvent:      "ReconcileError",
			eventNotExpected:   infrastructurev1beta2.FailureDomainEventReady,
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.FailureDomainFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().SetRegionCode(context.Background()).Return(nil)
				cs.EXPECT().ReconcileDRG(context.Background()).Return(nil)
				cs.EXPECT().ReconcileVCN(context.Background()).Return(nil)
				cs.EXPECT().ReconcileInternetGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileNatGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileServiceGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileNSG(context.Background()).Return(nil)
				cs.EXPECT().ReconcileRouteTable(context.Background()).Return(nil)
				cs.EXPECT().ReconcileSubnet(context.Background()).Return(nil)
				cs.EXPECT().ReconcileDRGVCNAttachment(context.Background()).Return(nil)
				cs.EXPECT().ReconcileDRGRPCAttachment(context.Background()).Return(nil)
				cs.EXPECT().ReconcileFailureDomains(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "drg vcn attachment reconciliation failure",
			expectedEvent:      "ReconcileError",
			eventNotExpected:   infrastructurev1beta2.DRGVCNAttachmentEventReady,
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.DRGVCNAttachmentReconciliationFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().SetRegionCode(context.Background()).Return(nil)
				cs.EXPECT().ReconcileDRG(context.Background()).Return(nil)
				cs.EXPECT().ReconcileVCN(context.Background()).Return(nil)
				cs.EXPECT().ReconcileInternetGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileNatGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileServiceGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileNSG(context.Background()).Return(nil)
				cs.EXPECT().ReconcileRouteTable(context.Background()).Return(nil)
				cs.EXPECT().ReconcileSubnet(context.Background()).Return(nil)
				cs.EXPECT().ReconcileDRGVCNAttachment(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "drg rpc attachment reconciliation failure",
			expectedEvent:      "ReconcileError",
			eventNotExpected:   infrastructurev1beta2.DRGRPCAttachmentEventReady,
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.DRGRPCAttachmentReconciliationFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().SetRegionCode(context.Background()).Return(nil)
				cs.EXPECT().ReconcileDRG(context.Background()).Return(nil)
				cs.EXPECT().ReconcileVCN(context.Background()).Return(nil)
				cs.EXPECT().ReconcileInternetGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileNatGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileServiceGateway(context.Background()).Return(nil)
				cs.EXPECT().ReconcileNSG(context.Background()).Return(nil)
				cs.EXPECT().ReconcileRouteTable(context.Background()).Return(nil)
				cs.EXPECT().ReconcileSubnet(context.Background()).Return(nil)
				cs.EXPECT().ReconcileDRGVCNAttachment(context.Background()).Return(nil)
				cs.EXPECT().ReconcileDRGRPCAttachment(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "skip vcn reconciliation",
			expectedEvent:      infrastructurev1beta2.ApiServerLoadBalancerEventReady,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionTrue, "", ""},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				ociCluster.Spec.NetworkSpec.SkipNetworkManagement = true
				cs.EXPECT().ReconcileFailureDomains(context.Background()).Return(nil)
				cs.EXPECT().ReconcileApiServerNLB(context.Background()).Return(nil)
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			defer teardown(t, g)
			setup(t, g)
			tc.testSpecificSetup(cs, ociCluster)
			ctx := context.Background()
			_, err := r.reconcile(ctx, log.FromContext(ctx), cs, ociCluster)
			actual := v1beta1conditions.Get(ociCluster, tc.conditionAssertion.conditionType)
			g.Expect(actual).To(Not(BeNil()))
			g.Expect(actual.Type).To(Equal(tc.conditionAssertion.conditionType))
			g.Expect(actual.Status).To(Equal(tc.conditionAssertion.status))
			g.Expect(actual.Severity).To(Equal(tc.conditionAssertion.severity))
			g.Expect(actual.Reason).To(Equal(tc.conditionAssertion.reason))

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

func TestOCIClusterReconciler_reconcileDelete(t *testing.T) {
	var (
		r          OCIClusterReconciler
		mockCtrl   *gomock.Controller
		recorder   *record.FakeRecorder
		ociCluster *infrastructurev1beta2.OCICluster
		cs         *mock_scope.MockClusterScopeClient
	)

	setup := func(t *testing.T, g *WithT) {
		mockCtrl = gomock.NewController(t)
		cs = mock_scope.NewMockClusterScopeClient(mockCtrl)
		ociCluster = &infrastructurev1beta2.OCICluster{
			TypeMeta:   metav1.TypeMeta{},
			ObjectMeta: metav1.ObjectMeta{},
			Spec:       infrastructurev1beta2.OCIClusterSpec{},
			Status:     infrastructurev1beta2.OCIClusterStatus{},
		}
		recorder = record.NewFakeRecorder(10)
		client := fake.NewClientBuilder().WithObjects(getSecret()).Build()
		r = OCIClusterReconciler{
			Client:   client,
			Scheme:   runtime.NewScheme(),
			Recorder: recorder,
		}
		//cs.EXPECT().GetOCIClusterAccessor().Return(ociClusterAccessor)
	}
	teardown := func(t *testing.T, g *WithT) {
		mockCtrl.Finish()
	}
	tests := []struct {
		name               string
		errorExpected      bool
		expectedEvent      string
		conditionAssertion conditionAssertion
		testSpecificSetup  func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster)
	}{
		{
			name: "all success",
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().DeleteApiServerNLB(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGRPCAttachment(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGVCNAttachment(context.Background()).Return(nil)
				cs.EXPECT().DeleteNSGs(context.Background()).Return(nil)
				cs.EXPECT().DeleteSubnets(context.Background()).Return(nil)
				cs.EXPECT().DeleteRouteTables(context.Background()).Return(nil)
				cs.EXPECT().DeleteSecurityLists(context.Background()).Return(nil)
				cs.EXPECT().DeleteServiceGateway(context.Background()).Return(nil)
				cs.EXPECT().DeleteNatGateway(context.Background()).Return(nil)
				cs.EXPECT().DeleteInternetGateway(context.Background()).Return(nil)
				cs.EXPECT().DeleteVCN(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRG(context.Background()).Return(nil)
			},
		},
		{
			name:               "drg rpc delete failure",
			expectedEvent:      "ReconcileError",
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.DRGRPCAttachmentReconciliationFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().DeleteApiServerNLB(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGRPCAttachment(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "drg vcn attachment delete failure",
			expectedEvent:      "ReconcileError",
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.DRGVCNAttachmentReconciliationFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().DeleteApiServerNLB(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGRPCAttachment(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGVCNAttachment(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "api server lb delete failure",
			expectedEvent:      "ReconcileError",
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.APIServerLoadBalancerFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().DeleteApiServerNLB(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "api server lb delete failure",
			expectedEvent:      "ReconcileError",
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.APIServerLoadBalancerFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().DeleteApiServerNLB(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "nsg delete failure",
			expectedEvent:      "ReconcileError",
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.NSGReconciliationFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().DeleteApiServerNLB(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGRPCAttachment(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGVCNAttachment(context.Background()).Return(nil)
				cs.EXPECT().DeleteNSGs(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "subnet delete failure",
			expectedEvent:      "ReconcileError",
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.SubnetReconciliationFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().DeleteApiServerNLB(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGRPCAttachment(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGVCNAttachment(context.Background()).Return(nil)
				cs.EXPECT().DeleteNSGs(context.Background()).Return(nil)
				cs.EXPECT().DeleteSubnets(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "route table delete failure",
			expectedEvent:      "ReconcileError",
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.RouteTableReconciliationFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().DeleteApiServerNLB(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGRPCAttachment(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGVCNAttachment(context.Background()).Return(nil)
				cs.EXPECT().DeleteNSGs(context.Background()).Return(nil)
				cs.EXPECT().DeleteSubnets(context.Background()).Return(nil)
				cs.EXPECT().DeleteRouteTables(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "security list delete failure",
			expectedEvent:      "ReconcileError",
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.SecurityListReconciliationFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().DeleteApiServerNLB(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGRPCAttachment(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGVCNAttachment(context.Background()).Return(nil)
				cs.EXPECT().DeleteNSGs(context.Background()).Return(nil)
				cs.EXPECT().DeleteSubnets(context.Background()).Return(nil)
				cs.EXPECT().DeleteRouteTables(context.Background()).Return(nil)
				cs.EXPECT().DeleteSecurityLists(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "service gateway delete failure",
			expectedEvent:      "ReconcileError",
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.ServiceGatewayReconciliationFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().DeleteApiServerNLB(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGRPCAttachment(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGVCNAttachment(context.Background()).Return(nil)
				cs.EXPECT().DeleteNSGs(context.Background()).Return(nil)
				cs.EXPECT().DeleteSubnets(context.Background()).Return(nil)
				cs.EXPECT().DeleteRouteTables(context.Background()).Return(nil)
				cs.EXPECT().DeleteSecurityLists(context.Background()).Return(nil)
				cs.EXPECT().DeleteServiceGateway(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "nat gateway delete failure",
			expectedEvent:      "ReconcileError",
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.NatGatewayReconciliationFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().DeleteApiServerNLB(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGRPCAttachment(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGVCNAttachment(context.Background()).Return(nil)
				cs.EXPECT().DeleteNSGs(context.Background()).Return(nil)
				cs.EXPECT().DeleteSubnets(context.Background()).Return(nil)
				cs.EXPECT().DeleteRouteTables(context.Background()).Return(nil)
				cs.EXPECT().DeleteSecurityLists(context.Background()).Return(nil)
				cs.EXPECT().DeleteServiceGateway(context.Background()).Return(nil)
				cs.EXPECT().DeleteNatGateway(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "internet gateway delete failure",
			expectedEvent:      "ReconcileError",
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.InternetGatewayReconciliationFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().DeleteApiServerNLB(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGRPCAttachment(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGVCNAttachment(context.Background()).Return(nil)
				cs.EXPECT().DeleteNSGs(context.Background()).Return(nil)
				cs.EXPECT().DeleteSubnets(context.Background()).Return(nil)
				cs.EXPECT().DeleteRouteTables(context.Background()).Return(nil)
				cs.EXPECT().DeleteSecurityLists(context.Background()).Return(nil)
				cs.EXPECT().DeleteServiceGateway(context.Background()).Return(nil)
				cs.EXPECT().DeleteNatGateway(context.Background()).Return(nil)
				cs.EXPECT().DeleteInternetGateway(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "delete vcn failure",
			expectedEvent:      "ReconcileError",
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.VcnReconciliationFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().DeleteApiServerNLB(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGRPCAttachment(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGVCNAttachment(context.Background()).Return(nil)
				cs.EXPECT().DeleteNSGs(context.Background()).Return(nil)
				cs.EXPECT().DeleteSubnets(context.Background()).Return(nil)
				cs.EXPECT().DeleteRouteTables(context.Background()).Return(nil)
				cs.EXPECT().DeleteSecurityLists(context.Background()).Return(nil)
				cs.EXPECT().DeleteServiceGateway(context.Background()).Return(nil)
				cs.EXPECT().DeleteNatGateway(context.Background()).Return(nil)
				cs.EXPECT().DeleteInternetGateway(context.Background()).Return(nil)
				cs.EXPECT().DeleteVCN(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name:               "delete drg failure",
			expectedEvent:      "ReconcileError",
			errorExpected:      true,
			conditionAssertion: conditionAssertion{infrastructurev1beta2.ClusterReadyCondition, corev1.ConditionFalse, clusterv1beta1.ConditionSeverityError, infrastructurev1beta2.DrgReconciliationFailedReason},
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				cs.EXPECT().DeleteApiServerNLB(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGRPCAttachment(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRGVCNAttachment(context.Background()).Return(nil)
				cs.EXPECT().DeleteNSGs(context.Background()).Return(nil)
				cs.EXPECT().DeleteSubnets(context.Background()).Return(nil)
				cs.EXPECT().DeleteRouteTables(context.Background()).Return(nil)
				cs.EXPECT().DeleteSecurityLists(context.Background()).Return(nil)
				cs.EXPECT().DeleteServiceGateway(context.Background()).Return(nil)
				cs.EXPECT().DeleteNatGateway(context.Background()).Return(nil)
				cs.EXPECT().DeleteInternetGateway(context.Background()).Return(nil)
				cs.EXPECT().DeleteVCN(context.Background()).Return(nil)
				cs.EXPECT().DeleteDRG(context.Background()).Return(errors.New("some error"))
			},
		},
		{
			name: "skip vcn deletion",
			testSpecificSetup: func(cs *mock_scope.MockClusterScopeClient, ociCluster *infrastructurev1beta2.OCICluster) {
				ociCluster.Spec.NetworkSpec.SkipNetworkManagement = true
				cs.EXPECT().DeleteApiServerNLB(context.Background()).Return(nil)
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			defer teardown(t, g)
			setup(t, g)
			tc.testSpecificSetup(cs, ociCluster)
			ctx := context.Background()
			_, err := r.reconcileDelete(ctx, log.FromContext(ctx), cs, ociCluster)
			actual := v1beta1conditions.Get(ociCluster, tc.conditionAssertion.conditionType)
			if tc.conditionAssertion != (conditionAssertion{}) {
				g.Expect(actual).To(Not(BeNil()))
				g.Expect(actual.Type).To(Equal(tc.conditionAssertion.conditionType))
				g.Expect(actual.Status).To(Equal(tc.conditionAssertion.status))
				g.Expect(actual.Severity).To(Equal(tc.conditionAssertion.severity))
				g.Expect(actual.Reason).To(Equal(tc.conditionAssertion.reason))
			}

			if tc.errorExpected {
				g.Expect(err).To(Not(BeNil()))
			} else {
				g.Expect(err).To(BeNil())
			}
			if tc.expectedEvent != "" {
				g.Eventually(recorder.Events).Should(Receive(ContainSubstring(tc.expectedEvent)))
			}
		})
	}
}

func getOciClusterWithNoOwner() *infrastructurev1beta2.OCICluster {
	ociCluster := &infrastructurev1beta2.OCICluster{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-cluster",
			Namespace: "test",
		},
		Spec: infrastructurev1beta2.OCIClusterSpec{
			CompartmentId: "test",
			ControlPlaneEndpoint: clusterv1beta1.APIEndpoint{
				Port: 6443,
			},
		},
	}
	ociCluster.OwnerReferences = []metav1.OwnerReference{}
	return ociCluster
}

func getOCIClusterWithOwner() *infrastructurev1beta2.OCICluster {
	ociCluster := getOciClusterWithNoOwner()
	ociCluster.OwnerReferences = []metav1.OwnerReference{
		{
			Name:       "test-cluster",
			Kind:       "Cluster",
			APIVersion: clusterv1.GroupVersion.String(),
		},
	}
	return ociCluster
}

func getPausedInfraCluster() *clusterv1.Cluster {
	infraRef := clusterv1.ContractVersionedObjectReference{
		Name: "oci-cluster",
	}
	return &clusterv1.Cluster{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-cluster",
			Namespace: "test",
		},
		Spec: clusterv1.ClusterSpec{
			InfrastructureRef: infraRef,
			Paused:            common.Bool(true),
		},
	}
}
