//go:build integration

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

package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	. "github.com/onsi/gomega"
	infrav1 "github.com/oracle/cluster-api-provider-oci/api/v1beta2"
	"github.com/oracle/cluster-api-provider-oci/cloud/scope"
	cloudutil "github.com/oracle/cluster-api-provider-oci/cloud/util"
	"github.com/oracle/cluster-api-provider-oci/controllers"
	expv1beta1 "github.com/oracle/cluster-api-provider-oci/exp/api/v1beta1"
	expinfrav1 "github.com/oracle/cluster-api-provider-oci/exp/api/v1beta2"
	expcontrollers "github.com/oracle/cluster-api-provider-oci/exp/controllers"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	"k8s.io/klog/v2/klogr"
	"k8s.io/utils/ptr"
	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	legacy "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions"
	standard "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions/v1beta2"
	v1beta1patch "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/patch"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

func expectModernHealth(g Gomega, object interface {
	client.Object
	standard.Setter
}, conditionType string, status metav1.ConditionStatus) {
	condition := standard.Get(object, conditionType)
	g.Expect(condition).NotTo(BeNil())
	g.Expect(condition.Status).To(Equal(status), "condition: %#v", condition)
	g.Expect(condition.Reason).NotTo(BeEmpty())
	g.Expect(condition.ObservedGeneration).To(BeNumerically("<=", object.GetGeneration()))
}

func TestConditionPatchPreservesConcurrentState(t *testing.T) {
	g := NewWithT(t)
	c, err := client.New(testEnvironment.Config, client.Options{Scheme: integrationScheme()})
	g.Expect(err).NotTo(HaveOccurred())
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "conditions-ownership-"}}
	g.Expect(c.Create(testContext, namespace)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, namespace) })
	object := &infrav1.OCIMachine{ObjectMeta: metav1.ObjectMeta{
		Name: "machine", Namespace: namespace.Name,
	}}
	g.Expect(c.Create(testContext, object)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, object) })
	g.Expect(c.Get(testContext, client.ObjectKeyFromObject(object), object)).To(Succeed())
	helper, err := v1beta1patch.NewHelper(object, c)
	g.Expect(err).NotTo(HaveOccurred())
	concurrent := object.DeepCopy()
	beforeSpec := concurrent.DeepCopy()
	concurrent.Spec.ProviderID = ptr.To("oci://current-instance")
	g.Expect(c.Patch(testContext, concurrent, client.MergeFrom(beforeSpec))).To(Succeed())
	g.Expect(c.Get(testContext, client.ObjectKeyFromObject(object), concurrent)).To(Succeed())
	beforeStatus := concurrent.DeepCopy()
	concurrent.Status.Ready = true
	legacy.MarkFalse(concurrent, "OtherLegacyCondition", "External", clusterv1beta1.ConditionSeverityWarning, "other writer")
	standard.Set(concurrent, metav1.Condition{
		Type:   "OtherControllerReady",
		Status: metav1.ConditionFalse,
		Reason: "External",
	})
	g.Expect(c.Status().Patch(testContext, concurrent, client.MergeFrom(beforeStatus))).To(Succeed())
	legacy.MarkTrue(object, infrav1.InstanceReadyCondition)
	standard.Set(object, metav1.Condition{
		Type:   string(infrav1.InstanceReadyCondition),
		Status: metav1.ConditionTrue,
		Reason: "Ready",
	})
	standard.Set(object, metav1.Condition{
		Type:   "Deleting",
		Status: metav1.ConditionFalse,
		Reason: "NotDeleting",
	})
	componentConditions := []string{string(infrav1.InstanceReadyCondition)}
	g.Expect(standard.SetSummaryCondition(object, object, "Ready", standard.ForConditionTypes(componentConditions))).To(Succeed())
	g.Expect(helper.Patch(testContext, object, v1beta1patch.WithOwnedConditions{
		Conditions: []clusterv1beta1.ConditionType{clusterv1beta1.ReadyCondition, clusterv1beta1.ConditionType("InstanceReady")},
	}, v1beta1patch.WithOwnedV1Beta2Conditions{
		Conditions: []string{"Ready", "Deleting", "InstanceReady"},
	})).To(Succeed())
	g.Eventually(func(g Gomega) {
		stored := &infrav1.OCIMachine{}
		g.Expect(c.Get(testContext, client.ObjectKeyFromObject(object), stored)).To(Succeed())
		g.Expect(stored.Spec.ProviderID).To(Equal(ptr.To("oci://current-instance")))
		g.Expect(stored.Status.Ready).To(BeTrue())
		g.Expect(legacy.Get(stored, "OtherLegacyCondition")).NotTo(BeNil())
		g.Expect(legacy.IsTrue(stored, infrav1.InstanceReadyCondition)).To(BeTrue())
		g.Expect(standard.IsFalse(stored, "OtherControllerReady")).To(BeTrue())
		expectModernHealth(g, stored, "Ready", metav1.ConditionTrue)
		g.Expect(standard.Get(stored, "Ready").ObservedGeneration).To(Equal(object.Generation))
	}).WithTimeout(10 * time.Second).WithPolling(50 * time.Millisecond).Should(Succeed())
}

func TestMachinePoolPersistsTerminalFailureConditionWithinMessageLimit(t *testing.T) {
	const maxMessageLength = 32768
	const overflowMessage = "See status.failureReason and status.failureMessage for terminal failure details."
	const reason = "CreateError"
	atLimit := strings.Repeat("é", maxMessageLength-len(reason)-len(": "))
	fourByteAtLimit := strings.Repeat("🧪", maxMessageLength)
	for _, tc := range []struct {
		name        string
		reason      *string
		message     string
		wantMessage string
	}{
		{name: "short failure", reason: ptr.To(reason), message: "pool creation failed", wantMessage: reason + ": pool creation failed"},
		{name: "combined message at the character limit", reason: ptr.To(reason), message: atLimit, wantMessage: reason + ": " + atLimit},
		{name: "four-byte characters at the limit", message: fourByteAtLimit, wantMessage: fourByteAtLimit},
		{name: "oversized failure message", message: strings.Repeat("x", maxMessageLength+1), wantMessage: overflowMessage},
		{name: "individually valid fields exceed limit together", reason: ptr.To(reason), message: atLimit + "é", wantMessage: overflowMessage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			fixture := createInstancePoolFixture(t, false, 1)
			c, err := client.New(testEnvironment.Config, client.Options{Scheme: integrationScheme()})
			g.Expect(err).NotTo(HaveOccurred())
			key := client.ObjectKeyFromObject(fixture.ociMachinePool)
			stored := &expinfrav1.OCIMachinePool{}
			g.Expect(c.Get(testContext, key, stored)).To(Succeed())
			before := stored.DeepCopy()
			stored.Status.FailureReason = tc.reason
			stored.Status.FailureMessage = ptr.To(tc.message)
			g.Expect(c.Status().Patch(testContext, stored, client.MergeFrom(before))).To(Succeed())

			unpauseCluster(t, fixture.cluster)
			reconciler := &expcontrollers.OCIMachinePoolReconciler{
				Client: c, ClientProvider: integrationClientProvider, Region: scope.MockTestRegion, Recorder: record.NewFakeRecorder(10),
			}
			_, err = reconciler.Reconcile(testContext, ctrl.Request{NamespacedName: key})
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(c.Get(testContext, key, stored)).To(Succeed())
			expectModernHealth(g, stored, clusterv1.ReadyCondition, metav1.ConditionFalse)
			condition := standard.Get(stored, clusterv1.ReadyCondition)
			g.Expect(condition.Reason).To(Equal(infrav1.ReconcileFailedReason))
			g.Expect(condition.Message).To(Equal(tc.wantMessage))
			g.Expect(stored.Status.FailureReason).To(Equal(tc.reason))
			g.Expect(stored.Status.FailureMessage).To(Equal(ptr.To(tc.message)))

			legacyPool := &expv1beta1.OCIMachinePool{}
			g.Expect(c.Get(testContext, key, legacyPool)).To(Succeed())
			expectModernHealth(g, legacyPool, clusterv1.ReadyCondition, metav1.ConditionFalse)
			g.Expect(standard.Get(legacyPool, clusterv1.ReadyCondition).Message).To(Equal(tc.wantMessage))
			g.Expect(legacyPool.Status.FailureMessage).To(Equal(ptr.To(tc.message)))
			g.Expect(legacyPool.Status.FailureReason).To(Equal(tc.reason))

			legacyPools := &expv1beta1.OCIMachinePoolList{}
			g.Expect(c.List(testContext, legacyPools, client.InNamespace(key.Namespace))).To(Succeed())
			g.Expect(legacyPools.Items).To(HaveLen(1))
			g.Expect(legacyPools.Items[0].UID).To(Equal(stored.UID))
		})
	}
}

func TestPoolMemberProducerPersistsObservedReadiness(t *testing.T) {
	g := NewWithT(t)
	c, err := client.New(testEnvironment.Config, client.Options{Scheme: integrationScheme()})
	g.Expect(err).NotTo(HaveOccurred())
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "member-observations-"}}
	g.Expect(c.Create(testContext, namespace)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, namespace) })
	pool := &expinfrav1.OCIMachinePool{ObjectMeta: metav1.ObjectMeta{Name: "parent", Namespace: namespace.Name}}
	g.Expect(c.Create(testContext, pool)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, pool) })
	logger := klogr.New()
	params := cloudutil.MachineParams{
		Client: c, Cluster: &clusterv1.Cluster{ObjectMeta: metav1.ObjectMeta{Name: "cluster"}},
		MachinePool:      &clusterv1.MachinePool{ObjectMeta: metav1.ObjectMeta{Name: "workers"}},
		InfraMachinePool: pool, InfraMachinePoolName: pool.Name, InfraMachinePoolKind: "OCIMachinePool",
		InfraMachinePoolUID: pool.UID, Namespace: namespace.Name, Logger: &logger,
		SpecInfraMachines: []expinfrav1.OCIMachinePoolMachine{{
			Spec: expinfrav1.OCIMachinePoolMachineSpec{OCID: ptr.To("ocid1.instance.oc1..observed"), ProviderID: ptr.To("oci://observed"), InstanceName: ptr.To("observed")},
		}},
	}
	g.Expect(cloudutil.CreateMachinePoolMachinesIfNotExists(testContext, params)).To(Succeed())
	list := &expinfrav1.OCIMachinePoolMachineList{}
	g.Expect(c.List(testContext, list, client.InNamespace(namespace.Name))).To(Succeed())
	g.Expect(list.Items).To(HaveLen(1))
	member := list.Items[0].DeepCopy()
	uid := member.UID
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, member) })
	g.Expect(member.Status.Ready).To(BeFalse())
	expectModernHealth(g, member, "Ready", metav1.ConditionFalse)
	for _, ready := range []bool{true, false} {
		params.SpecInfraMachines[0].Status.Ready = ready
		g.Expect(cloudutil.CreateMachinePoolMachinesIfNotExists(testContext, params)).To(Succeed())
		g.Expect(c.Get(testContext, client.ObjectKeyFromObject(member), member)).To(Succeed())
		// Legacy readiness records completed provisioning; the condition tracks current health.
		g.Expect(member.Status.Ready).To(BeTrue())
		g.Expect(member.UID).To(Equal(uid))
		g.Expect(member.Spec.ProviderID).To(Equal(ptr.To("oci://observed")))
		status := metav1.ConditionFalse
		if ready {
			status = metav1.ConditionTrue
		}
		expectModernHealth(g, member, "Ready", status)
	}

	// An individually paused member must retain its health even when the parent observes a change.
	readyBeforePause := standard.Get(member, "Ready").DeepCopy()
	beforePause := member.DeepCopy()
	member.Annotations = map[string]string{clusterv1.PausedAnnotation: ""}
	g.Expect(c.Patch(testContext, member, client.MergeFrom(beforePause))).To(Succeed())
	params.SpecInfraMachines[0].Status.Ready = true
	g.Expect(cloudutil.CreateMachinePoolMachinesIfNotExists(testContext, params)).To(Succeed())
	g.Expect(c.Get(testContext, client.ObjectKeyFromObject(member), member)).To(Succeed())
	g.Expect(member.Status.Ready).To(BeTrue())
	g.Expect(standard.Get(member, "Ready")).To(Equal(readyBeforePause))

	beforeResume := member.DeepCopy()
	delete(member.Annotations, clusterv1.PausedAnnotation)
	g.Expect(c.Patch(testContext, member, client.MergeFrom(beforeResume))).To(Succeed())
	g.Expect(cloudutil.CreateMachinePoolMachinesIfNotExists(testContext, params)).To(Succeed())
	g.Expect(c.Get(testContext, client.ObjectKeyFromObject(member), member)).To(Succeed())
	g.Expect(member.Status.Ready).To(BeTrue())
	expectModernHealth(g, member, "Ready", metav1.ConditionTrue)
	params.SpecInfraMachines[0].Status.Ready = false
	g.Expect(cloudutil.CreateMachinePoolMachinesIfNotExists(testContext, params)).To(Succeed())

	params.Cluster.Spec.Paused = ptr.To(true)
	params.SpecInfraMachines[0].Status.Ready = true
	g.Expect(cloudutil.CreateMachinePoolMachinesIfNotExists(testContext, params)).To(Succeed())
	g.Expect(c.Get(testContext, client.ObjectKeyFromObject(member), member)).To(Succeed())
	g.Expect(member.Status.Ready).To(BeTrue())
	expectModernHealth(g, member, "Ready", metav1.ConditionFalse)
	params.Cluster.Spec.Paused = ptr.To(false)
	pool.Annotations = map[string]string{"cluster.x-k8s.io/paused": "true"}
	g.Expect(cloudutil.CreateMachinePoolMachinesIfNotExists(testContext, params)).To(Succeed())
	g.Expect(c.Get(testContext, client.ObjectKeyFromObject(member), member)).To(Succeed())
	g.Expect(member.Status.Ready).To(BeTrue())
	expectModernHealth(g, member, "Ready", metav1.ConditionFalse)
	params.SpecInfraMachines = nil
	g.Expect(cloudutil.DeleteOrphanedMachinePoolMachines(testContext, params)).To(Succeed())
	g.Expect(c.Get(testContext, client.ObjectKeyFromObject(member), member)).To(Succeed())
}

func TestPoolMemberProducerRetriesWithStaleCache(t *testing.T) {
	g := NewWithT(t)
	liveClient, err := client.NewWithWatch(testEnvironment.Config, client.Options{Scheme: integrationScheme()})
	g.Expect(err).NotTo(HaveOccurred())
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "member-stale-cache-"}}
	g.Expect(liveClient.Create(testContext, namespace)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, namespace) })
	pool := &expinfrav1.OCIMachinePool{ObjectMeta: metav1.ObjectMeta{Name: "parent", Namespace: namespace.Name}}
	g.Expect(liveClient.Create(testContext, pool)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, pool) })

	statusWriteError := errors.New("temporary failure writing member status")
	const concurrentCondition = "OtherControllerReady"
	statusWrites := 0
	cachedClient := interceptor.NewClient(liveClient, interceptor.Funcs{
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			if members, ok := list.(*expinfrav1.OCIMachinePoolMachineList); ok {
				members.Items = nil
				return nil
			}
			return c.List(ctx, list, opts...)
		},
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if _, ok := obj.(*expinfrav1.OCIMachinePoolMachine); ok {
				return apierrors.NewNotFound(expinfrav1.GroupVersion.WithResource("ocimachinepoolmachines").GroupResource(), key.Name)
			}
			return c.Get(ctx, key, obj, opts...)
		},
		SubResourcePatch: func(ctx context.Context, c client.Client, subResource string, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
			if subResource == "status" {
				statusWrites++
				switch statusWrites {
				case 1:
					return statusWriteError
				case 2:
					// Change the resource version between the producer's live read and its patch.
					latest := &expinfrav1.OCIMachinePoolMachine{}
					if err := c.Get(ctx, client.ObjectKeyFromObject(obj), latest); err != nil {
						return err
					}
					before := latest.DeepCopy()
					standard.Set(latest, metav1.Condition{Type: concurrentCondition, Status: metav1.ConditionTrue, Reason: "Ready"})
					if err := c.Status().Patch(ctx, latest, client.MergeFrom(before)); err != nil {
						return err
					}
				}
			}
			return c.SubResource(subResource).Patch(ctx, obj, patch, opts...)
		},
	})
	logger := klogr.New()
	ocid := "ocid1.instance.oc1..stale-cache"
	params := cloudutil.MachineParams{
		Client: cachedClient, APIReader: liveClient, Cluster: &clusterv1.Cluster{ObjectMeta: metav1.ObjectMeta{Name: "cluster"}},
		MachinePool:      &clusterv1.MachinePool{ObjectMeta: metav1.ObjectMeta{Name: "workers"}},
		InfraMachinePool: pool, InfraMachinePoolName: pool.Name, InfraMachinePoolKind: "OCIMachinePool",
		InfraMachinePoolUID: pool.UID, Namespace: namespace.Name, Logger: &logger,
		SpecInfraMachines: []expinfrav1.OCIMachinePoolMachine{{
			Spec:   expinfrav1.OCIMachinePoolMachineSpec{OCID: &ocid, ProviderID: ptr.To("oci://stale-cache"), InstanceName: ptr.To("stale-cache")},
			Status: expinfrav1.OCIMachinePoolMachineStatus{Ready: true},
		}},
	}
	// Reach the status write despite the stale Get, then retry with both Get and List still stale.
	g.Expect(cloudutil.CreateMachinePoolMachinesIfNotExists(testContext, params)).To(MatchError(statusWriteError))
	members := &expinfrav1.OCIMachinePoolMachineList{}
	g.Expect(liveClient.List(testContext, members, client.InNamespace(namespace.Name))).To(Succeed())
	g.Expect(members.Items).To(HaveLen(1))
	member := members.Items[0].DeepCopy()
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, member) })
	g.Expect(member.Status.Ready).To(BeFalse())

	g.Expect(cloudutil.CreateMachinePoolMachinesIfNotExists(testContext, params)).To(Succeed())
	g.Expect(liveClient.List(testContext, members, client.InNamespace(namespace.Name))).To(Succeed())
	g.Expect(members.Items).To(HaveLen(1))
	g.Expect(members.Items[0].UID).To(Equal(member.UID))
	g.Expect(members.Items[0].Spec.OCID).To(Equal(&ocid))
	g.Expect(members.Items[0].Status.Ready).To(BeTrue())
	expectModernHealth(g, &members.Items[0], clusterv1.ReadyCondition, metav1.ConditionTrue)
	expectModernHealth(g, &members.Items[0], concurrentCondition, metav1.ConditionTrue)
}

func TestPoolMemberProducerPreservesDeletionConditions(t *testing.T) {
	g := NewWithT(t)
	liveClient, err := client.NewWithWatch(testEnvironment.Config, client.Options{Scheme: integrationScheme()})
	g.Expect(err).NotTo(HaveOccurred())
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "member-deleting-"}}
	g.Expect(liveClient.Create(testContext, namespace)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, namespace) })

	const holdFinalizer = "test.infrastructure.cluster.x-k8s.io/hold"
	member := &expinfrav1.OCIMachinePoolMachine{
		ObjectMeta: metav1.ObjectMeta{
			Name: "member", Namespace: namespace.Name,
			Labels:     map[string]string{clusterv1.ClusterNameLabel: "cluster", clusterv1.MachinePoolNameLabel: "workers"},
			Finalizers: []string{holdFinalizer, expinfrav1.MachinePoolMachineFinalizer},
		},
		Spec: expinfrav1.OCIMachinePoolMachineSpec{
			OCID: ptr.To("ocid1.instance.oc1..deleting"), ProviderID: ptr.To("oci://deleting"), InstanceName: ptr.To("deleting"),
		},
	}
	g.Expect(liveClient.Create(testContext, member)).To(Succeed())
	key := client.ObjectKeyFromObject(member)
	t.Cleanup(func() {
		stored := &expinfrav1.OCIMachinePoolMachine{}
		if err := liveClient.Get(testContext, key, stored); apierrors.IsNotFound(err) {
			return
		} else {
			g.Expect(err).NotTo(HaveOccurred())
		}
		before := stored.DeepCopy()
		controllerutil.RemoveFinalizer(stored, holdFinalizer)
		g.Expect(client.IgnoreNotFound(liveClient.Patch(testContext, stored, client.MergeFrom(before)))).To(Succeed())
		deleteAndIgnoreNotFound(t, stored)
	})
	setLegacyReady(t, member, true)

	deletionStarted := false
	producerSawConflict := false
	producerWroteReady := false
	producerClient := interceptor.NewClient(liveClient, interceptor.Funcs{
		SubResourcePatch: func(ctx context.Context, c client.Client, subResource string, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
			if subResource == "status" && !deletionStarted {
				// The producer has read the member already. Let its own controller finish setting deletion status.
				deletionStarted = true
				g.Expect(c.Delete(ctx, member)).To(Succeed())
				g.Eventually(func(g Gomega) {
					stored := &expinfrav1.OCIMachinePoolMachine{}
					g.Expect(c.Get(ctx, key, stored)).To(Succeed())
					g.Expect(stored.GetFinalizers()).To(ConsistOf(holdFinalizer))
					expectModernHealth(g, stored, clusterv1.DeletingCondition, metav1.ConditionTrue)
					expectModernHealth(g, stored, clusterv1.ReadyCondition, metav1.ConditionFalse)
				}).WithTimeout(10 * time.Second).WithPolling(25 * time.Millisecond).Should(Succeed())
			}
			err := c.SubResource(subResource).Patch(ctx, obj, patch, opts...)
			producerSawConflict = producerSawConflict || apierrors.IsConflict(err)
			if err == nil && standard.IsTrue(obj.(*expinfrav1.OCIMachinePoolMachine), clusterv1.ReadyCondition) {
				// Check the saved patch response before the member controller can correct another write.
				producerWroteReady = true
			}
			return err
		},
	})
	logger := klogr.New()
	g.Expect(cloudutil.CreateMachinePoolMachinesIfNotExists(testContext, cloudutil.MachineParams{
		Client: producerClient, APIReader: liveClient,
		Cluster:     &clusterv1.Cluster{ObjectMeta: metav1.ObjectMeta{Name: "cluster"}},
		MachinePool: &clusterv1.MachinePool{ObjectMeta: metav1.ObjectMeta{Name: "workers"}},
		Namespace:   namespace.Name,
		Logger:      &logger,
		SpecInfraMachines: []expinfrav1.OCIMachinePoolMachine{{
			Spec: member.Spec, Status: expinfrav1.OCIMachinePoolMachineStatus{Ready: true},
		}},
	})).To(Succeed())
	g.Expect(deletionStarted).To(BeTrue())
	g.Expect(producerSawConflict).To(BeTrue(), "the producer's version should be stale after deletion starts")
	g.Expect(producerWroteReady).To(BeFalse(), "the producer must never publish Ready=True after deletion starts")
	stored := &expinfrav1.OCIMachinePoolMachine{}
	g.Expect(liveClient.Get(testContext, key, stored)).To(Succeed())
	g.Expect(stored.Status.Ready).To(BeTrue())
	expectModernHealth(g, stored, clusterv1.DeletingCondition, metav1.ConditionTrue)
	expectModernHealth(g, stored, clusterv1.ReadyCondition, metav1.ConditionFalse)
	g.Expect(standard.Get(stored, clusterv1.ReadyCondition).Reason).To(Equal(clusterv1.DeletingReason))
}

func TestPoolMemberDeletionCompletesWhileParentClusterIsPaused(t *testing.T) {
	g := NewWithT(t)
	c, err := client.New(testEnvironment.Config, client.Options{Scheme: integrationScheme()})
	g.Expect(err).NotTo(HaveOccurred())
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "member-pause-"}}
	g.Expect(c.Create(testContext, namespace)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, namespace) })
	cluster := &clusterv1.Cluster{ObjectMeta: metav1.ObjectMeta{Name: "cluster", Namespace: namespace.Name}, Spec: clusterv1.ClusterSpec{Paused: ptr.To(true)}}
	g.Expect(c.Create(testContext, cluster)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, cluster) })
	member := &expinfrav1.OCIMachinePoolMachine{ObjectMeta: metav1.ObjectMeta{
		Name: "member", Namespace: namespace.Name,
		Labels:     map[string]string{clusterv1.ClusterNameLabel: cluster.Name},
		Finalizers: []string{expinfrav1.MachinePoolMachineFinalizer},
	}}
	g.Expect(c.Create(testContext, member)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, member) })
	key := client.ObjectKeyFromObject(member)
	// Wait for the controller cache to observe the Cluster before deleting its paused member.
	g.Eventually(func() error {
		return testEnvironment.Get(testContext, client.ObjectKeyFromObject(cluster), &clusterv1.Cluster{})
	}).WithTimeout(10 * time.Second).WithPolling(50 * time.Millisecond).Should(Succeed())
	g.Expect(c.Delete(testContext, member)).To(Succeed())
	g.Eventually(func() bool {
		return apierrors.IsNotFound(c.Get(testContext, key, &expinfrav1.OCIMachinePoolMachine{}))
	}).WithTimeout(10 * time.Second).WithPolling(50 * time.Millisecond).Should(BeTrue())
}

// setLegacyReady updates only the compatibility bit, preserving controller-owned conditions.
func setLegacyReady(t *testing.T, object client.Object, ready bool) {
	t.Helper()
	data, err := json.Marshal(map[string]interface{}{"status": map[string]interface{}{"ready": ready}})
	g := NewWithT(t)
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(testEnvironment.Status().Patch(testContext, object, client.RawPatch(types.MergePatchType, data))).To(Succeed())
}

func TestClusterIdentityDenialPersistsConditions(t *testing.T) {
	type clusterWithConditions interface {
		client.Object
		legacy.Setter
		standard.Setter
	}
	g := NewWithT(t)
	c, err := client.New(testEnvironment.Config, client.Options{Scheme: integrationScheme()})
	g.Expect(err).NotTo(HaveOccurred())
	recorder := record.NewFakeRecorder(20)
	identityRef := &corev1.ObjectReference{Name: "identity"}
	selfManaged := &infrav1.OCICluster{
		Spec: infrav1.OCIClusterSpec{CompartmentId: "ocid1.compartment.oc1..test", IdentityRef: identityRef},
	}
	managed := &infrav1.OCIManagedCluster{
		Spec: infrav1.OCIManagedClusterSpec{CompartmentId: "ocid1.compartment.oc1..test", IdentityRef: identityRef},
	}
	for _, tc := range []struct {
		name      string
		object    clusterWithConditions
		reconcile func(context.Context, ctrl.Request) (ctrl.Result, error)
		ready     func() bool
	}{
		{"OCICluster", selfManaged, (&controllers.OCIClusterReconciler{Client: c, Recorder: recorder}).Reconcile, func() bool { return selfManaged.Status.Ready }},
		{"OCIManagedCluster", managed, (&controllers.OCIManagedClusterReconciler{Client: c, Recorder: recorder}).Reconcile, func() bool { return managed.Status.Ready }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "identity-denial-"}}
			g.Expect(c.Create(testContext, namespace)).To(Succeed())
			t.Cleanup(func() { deleteAndIgnoreNotFound(t, namespace) })
			owner := &clusterv1.Cluster{
				ObjectMeta: metav1.ObjectMeta{Name: "owner", Namespace: namespace.Name},
				Spec: clusterv1.ClusterSpec{
					InfrastructureRef: clusterv1.ContractVersionedObjectReference{APIGroup: infrav1.GroupVersion.Group, Kind: tc.name, Name: "infra"},
				},
			}
			g.Expect(c.Create(testContext, owner)).To(Succeed())
			t.Cleanup(func() { deleteAndIgnoreNotFound(t, owner) })
			identity := &infrav1.OCIClusterIdentity{
				ObjectMeta: metav1.ObjectMeta{Name: identityRef.Name, Namespace: namespace.Name},
				Spec: infrav1.OCIClusterIdentitySpec{
					Type: infrav1.UserPrincipal, AllowedNamespaces: &infrav1.AllowedNamespaces{NamespaceList: []string{namespace.Name}},
				},
			}
			g.Expect(c.Create(testContext, identity)).To(Succeed())
			t.Cleanup(func() { deleteAndIgnoreNotFound(t, identity) })

			// Seed the status of an already-healthy cluster before exercising the denial.
			tc.object.SetNamespace(namespace.Name)
			tc.object.SetName("infra")
			g.Expect(c.Create(testContext, tc.object)).To(Succeed())
			t.Cleanup(func() { deleteAndIgnoreNotFound(t, tc.object) })
			setLegacyReady(t, tc.object, true)
			before := tc.object.DeepCopyObject().(client.Object)
			for _, conditionType := range []clusterv1beta1.ConditionType{infrav1.ClusterReadyCondition, clusterv1beta1.ReadyCondition} {
				legacy.MarkTrue(tc.object, conditionType)
				standard.Set(tc.object, metav1.Condition{Type: string(conditionType), Status: metav1.ConditionTrue, Reason: clusterv1.ReadyReason})
			}
			g.Expect(c.Status().Patch(testContext, tc.object, client.MergeFrom(before))).To(Succeed())

			identity.Spec.AllowedNamespaces = nil
			g.Expect(c.Update(testContext, identity)).To(Succeed())
			// Attach the owner after revoking access so the background controller cannot use live credentials.
			before = tc.object.DeepCopyObject().(client.Object)
			tc.object.SetOwnerReferences([]metav1.OwnerReference{*metav1.NewControllerRef(owner, clusterv1.GroupVersion.WithKind("Cluster"))})
			g.Expect(c.Patch(testContext, tc.object, client.MergeFrom(before))).To(Succeed())

			key := client.ObjectKeyFromObject(tc.object)
			_, err := tc.reconcile(testContext, ctrl.Request{NamespacedName: key})
			g.Expect(err).To(MatchError("OCIClusterIdentity list of allowed namespaces doesn't include current cluster namespace " + namespace.Name))
			g.Expect(c.Get(testContext, key, tc.object)).To(Succeed())
			g.Expect(legacy.IsFalse(tc.object, infrav1.ClusterReadyCondition)).To(BeTrue())
			g.Expect(legacy.GetReason(tc.object, infrav1.ClusterReadyCondition)).To(Equal(infrav1.NamespaceNotAllowedByIdentity))
			g.Expect(legacy.IsFalse(tc.object, clusterv1beta1.ReadyCondition)).To(BeTrue())
			expectModernHealth(g, tc.object, string(infrav1.ClusterReadyCondition), metav1.ConditionFalse)
			g.Expect(standard.Get(tc.object, string(infrav1.ClusterReadyCondition)).Reason).To(Equal(infrav1.NamespaceNotAllowedByIdentity))
			expectModernHealth(g, tc.object, clusterv1.ReadyCondition, metav1.ConditionFalse)
			g.Expect(tc.ready()).To(BeTrue(), "the legacy readiness boolean records completed provisioning")
		})
	}
}

func TestExternallyManagedClustersDoNotPublishConditions(t *testing.T) {
	g := NewWithT(t)
	c, err := client.New(testEnvironment.Config, client.Options{Scheme: integrationScheme()})
	g.Expect(err).NotTo(HaveOccurred())
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "externally-managed-"}}
	g.Expect(c.Create(testContext, namespace)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, namespace) })
	owner := &clusterv1.Cluster{
		ObjectMeta: metav1.ObjectMeta{Name: "owner", Namespace: namespace.Name},
		Spec: clusterv1.ClusterSpec{
			InfrastructureRef: clusterv1.ContractVersionedObjectReference{APIGroup: infrav1.GroupVersion.Group, Kind: "OCICluster", Name: "external"},
		},
	}
	g.Expect(c.Create(testContext, owner)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, owner) })
	object := &infrav1.OCICluster{
		ObjectMeta: metav1.ObjectMeta{
			Name:            "external",
			Namespace:       namespace.Name,
			Annotations:     map[string]string{clusterv1.ManagedByAnnotation: "external"},
			OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(owner, clusterv1.GroupVersion.WithKind("Cluster"))},
		},
		Spec: infrav1.OCIClusterSpec{CompartmentId: "ocid1.compartment.oc1..external"},
	}
	g.Expect(c.Create(testContext, object)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, object) })
	g.Consistently(func(g Gomega) {
		stored := &infrav1.OCICluster{}
		g.Expect(c.Get(testContext, client.ObjectKeyFromObject(object), stored)).To(Succeed())
		g.Expect(stored.Status.V1Beta2).To(BeNil())
		g.Expect(stored.Finalizers).To(BeEmpty())
	}).WithTimeout(300 * time.Millisecond).WithPolling(50 * time.Millisecond).Should(Succeed())
}

func TestMissingMachinePrerequisitesDoNotPublishConditions(t *testing.T) {
	g := NewWithT(t)
	c, err := client.New(testEnvironment.Config, client.Options{Scheme: integrationScheme()})
	g.Expect(err).NotTo(HaveOccurred())
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "conditions-prerequisites-"}}
	g.Expect(c.Create(testContext, namespace)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, namespace) })

	owner := &clusterv1.Machine{
		ObjectMeta: metav1.ObjectMeta{Name: "owner", Namespace: namespace.Name},
		Spec: clusterv1.MachineSpec{
			ClusterName:       "missing-cluster",
			Bootstrap:         clusterv1.Bootstrap{DataSecretName: ptr.To("unused-bootstrap")},
			InfrastructureRef: clusterv1.ContractVersionedObjectReference{APIGroup: infrav1.GroupVersion.Group, Kind: "OCIMachine", Name: "missing-cluster"},
		},
	}
	g.Expect(c.Create(testContext, owner)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, owner) })
	objects := []*infrav1.OCIMachine{
		{ObjectMeta: metav1.ObjectMeta{Name: "missing-owner", Namespace: namespace.Name}},
		{ObjectMeta: metav1.ObjectMeta{
			Name: "missing-cluster", Namespace: namespace.Name,
			Labels:          map[string]string{clusterv1.ClusterNameLabel: "missing-cluster"},
			OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(owner, clusterv1.GroupVersion.WithKind("Machine"))},
		}},
	}
	reconciler := &controllers.OCIMachineReconciler{Client: c, Recorder: record.NewFakeRecorder(10)}
	for _, object := range objects {
		g.Expect(c.Create(testContext, object)).To(Succeed())
		t.Cleanup(func() { deleteAndIgnoreNotFound(t, object) })
		_, err := reconciler.Reconcile(testContext, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(object)})
		g.Expect(err).NotTo(HaveOccurred())
	}
	g.Consistently(func(g Gomega) {
		for _, object := range objects {
			stored := &infrav1.OCIMachine{}
			g.Expect(c.Get(testContext, client.ObjectKeyFromObject(object), stored)).To(Succeed())
			g.Expect(stored.Status.V1Beta2).To(BeNil())
			g.Expect(stored.Status.Conditions).To(BeEmpty())
			g.Expect(stored.Finalizers).To(BeEmpty())
		}
	}).WithTimeout(time.Second).WithPolling(50 * time.Millisecond).Should(Succeed())
}

func TestPausedMachineEventsAreFilteredBeforeOwnerLookup(t *testing.T) {
	g := NewWithT(t)
	c, err := client.New(testEnvironment.Config, client.Options{Scheme: integrationScheme()})
	g.Expect(err).NotTo(HaveOccurred())
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{GenerateName: "paused-machine-events-"}}
	g.Expect(c.Create(testContext, namespace)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, namespace) })
	machine := &infrav1.OCIMachine{ObjectMeta: metav1.ObjectMeta{
		Name: "paused", Namespace: namespace.Name,
		Annotations: map[string]string{clusterv1.PausedAnnotation: ""},
	}}
	g.Expect(c.Create(testContext, machine)).To(Succeed())
	t.Cleanup(func() { deleteAndIgnoreNotFound(t, machine) })

	hasOwnerLookupEvent := func() (bool, error) {
		events := &corev1.EventList{}
		if err := c.List(testContext, events, client.InNamespace(namespace.Name)); err != nil {
			return false, err
		}
		for _, event := range events.Items {
			if event.InvolvedObject.UID == machine.UID && event.Reason == "OwnerRefNotSet" {
				return true, nil
			}
		}
		return false, nil
	}
	g.Consistently(hasOwnerLookupEvent).WithTimeout(time.Second).WithPolling(50 * time.Millisecond).Should(BeFalse())

	before := machine.DeepCopy()
	delete(machine.Annotations, clusterv1.PausedAnnotation)
	g.Expect(c.Patch(testContext, machine, client.MergeFrom(before))).To(Succeed())
	g.Eventually(hasOwnerLookupEvent).WithTimeout(10 * time.Second).WithPolling(50 * time.Millisecond).Should(BeTrue())
}

func TestDeletingInfrastructureReportsStatusWhenOCIAccessIsDenied(t *testing.T) {
	type infrastructureObject interface {
		client.Object
		standard.Setter
	}
	const namespace = "identity-deletion"
	cluster := &clusterv1.Cluster{
		ObjectMeta: metav1.ObjectMeta{Name: "cluster", Namespace: namespace},
		Spec: clusterv1.ClusterSpec{InfrastructureRef: clusterv1.ContractVersionedObjectReference{
			APIGroup: infrav1.GroupVersion.Group, Kind: "OCIManagedCluster", Name: "infra",
		}},
	}
	infra := &infrav1.OCIManagedCluster{
		ObjectMeta: metav1.ObjectMeta{Name: "infra", Namespace: namespace},
		Spec:       infrav1.OCIManagedClusterSpec{IdentityRef: &corev1.ObjectReference{Name: "identity"}},
	}
	identity := &infrav1.OCIClusterIdentity{ObjectMeta: metav1.ObjectMeta{Name: "identity", Namespace: namespace}}
	machine := &clusterv1.Machine{ObjectMeta: metav1.ObjectMeta{Name: "machine", Namespace: namespace}}
	pool := &clusterv1.MachinePool{ObjectMeta: metav1.ObjectMeta{Name: "pool", Namespace: namespace}}

	for _, tc := range []struct {
		name      string
		object    infrastructureObject
		owner     *metav1.OwnerReference
		finalizer string
		reconcile func(client.Client, record.EventRecorder) func(context.Context, ctrl.Request) (ctrl.Result, error)
	}{
		{
			name: "OCIMachine", object: &infrav1.OCIMachine{Status: infrav1.OCIMachineStatus{Ready: true}},
			owner: metav1.NewControllerRef(machine, clusterv1.GroupVersion.WithKind("Machine")), finalizer: infrav1.MachineFinalizer,
			reconcile: func(c client.Client, recorder record.EventRecorder) func(context.Context, ctrl.Request) (ctrl.Result, error) {
				return (&controllers.OCIMachineReconciler{Client: c, Recorder: recorder}).Reconcile
			},
		},
		{
			name: "OCIMachinePool", object: &expinfrav1.OCIMachinePool{Status: expinfrav1.OCIMachinePoolStatus{Ready: true}},
			owner: metav1.NewControllerRef(pool, clusterv1.GroupVersion.WithKind("MachinePool")), finalizer: expinfrav1.MachinePoolFinalizer,
			reconcile: func(c client.Client, recorder record.EventRecorder) func(context.Context, ctrl.Request) (ctrl.Result, error) {
				return (&expcontrollers.OCIMachinePoolReconciler{Client: c, Recorder: recorder}).Reconcile
			},
		},
		{
			name: "OCIManagedMachinePool", object: &expinfrav1.OCIManagedMachinePool{Status: expinfrav1.OCIManagedMachinePoolStatus{Ready: true}},
			owner: metav1.NewControllerRef(pool, clusterv1.GroupVersion.WithKind("MachinePool")), finalizer: expinfrav1.ManagedMachinePoolFinalizer,
			reconcile: func(c client.Client, recorder record.EventRecorder) func(context.Context, ctrl.Request) (ctrl.Result, error) {
				return (&expcontrollers.OCIManagedMachinePoolReconciler{Client: c, Recorder: recorder}).Reconcile
			},
		},
		{
			name: "OCIVirtualMachinePool", object: &expinfrav1.OCIVirtualMachinePool{Status: expinfrav1.OCIVirtualMachinePoolStatus{Ready: true}},
			owner: metav1.NewControllerRef(pool, clusterv1.GroupVersion.WithKind("MachinePool")), finalizer: expinfrav1.VirtualMachinePoolFinalizer,
			reconcile: func(c client.Client, recorder record.EventRecorder) func(context.Context, ctrl.Request) (ctrl.Result, error) {
				return (&expcontrollers.OCIVirtualMachinePoolReconciler{Client: c, Recorder: recorder}).Reconcile
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			tc.object.SetName("deleting")
			tc.object.SetNamespace(namespace)
			tc.object.SetLabels(map[string]string{clusterv1.ClusterNameLabel: cluster.Name})
			tc.object.SetOwnerReferences([]metav1.OwnerReference{*tc.owner})
			tc.object.SetFinalizers([]string{tc.finalizer})
			standard.Set(tc.object, metav1.Condition{Type: clusterv1.ReadyCondition, Status: metav1.ConditionTrue, Reason: clusterv1.ReadyReason})
			standard.Set(tc.object, metav1.Condition{Type: clusterv1.DeletingCondition, Status: metav1.ConditionFalse, Reason: clusterv1.NotDeletingReason})
			c := fake.NewClientBuilder().WithScheme(integrationScheme()).
				WithObjects(cluster, infra, identity, machine, pool, tc.object).
				WithStatusSubresource(tc.object).Build()
			g.Expect(c.Delete(testContext, tc.object)).To(Succeed())

			key := client.ObjectKeyFromObject(tc.object)
			reconcile := tc.reconcile(c, record.NewFakeRecorder(10))
			_, err := reconcile(testContext, ctrl.Request{NamespacedName: key})
			g.Expect(err).To(MatchError(ContainSubstring("OCIClusterIdentity list of allowed namespaces")))
			g.Expect(c.Get(testContext, key, tc.object)).To(Succeed())
			g.Expect(tc.object.GetFinalizers()).To(ConsistOf(tc.finalizer))
			g.Expect(tc.object).To(HaveField("Status.Ready", BeTrue()))
			expectModernHealth(g, tc.object, clusterv1.DeletingCondition, metav1.ConditionTrue)
			expectModernHealth(g, tc.object, clusterv1.ReadyCondition, metav1.ConditionFalse)
		})
	}
}

func TestUnavailablePoolMemberReportsNotReadyWhileOwnerDeletionWaits(t *testing.T) {
	const namespace = "member-termination-hook"
	cluster := &clusterv1.Cluster{ObjectMeta: metav1.ObjectMeta{Name: "cluster", Namespace: namespace}}
	pool := &clusterv1.MachinePool{ObjectMeta: metav1.ObjectMeta{Name: "workers", Namespace: namespace}}
	newMember := func(name string) (*expinfrav1.OCIMachinePoolMachine, *clusterv1.Machine) {
		owner := &clusterv1.Machine{ObjectMeta: metav1.ObjectMeta{
			Name: name, Namespace: namespace,
			Finalizers:  []string{clusterv1.MachineFinalizer},
			Annotations: map[string]string{clusterv1.PreTerminateDeleteHookAnnotationPrefix + "test": ""},
		}}
		member := &expinfrav1.OCIMachinePoolMachine{
			ObjectMeta: metav1.ObjectMeta{
				Name: name, Namespace: namespace,
				Labels:          map[string]string{clusterv1.ClusterNameLabel: cluster.Name, clusterv1.MachinePoolNameLabel: pool.Name},
				OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(owner, clusterv1.GroupVersion.WithKind("Machine"))},
			},
			Spec:   expinfrav1.OCIMachinePoolMachineSpec{OCID: ptr.To("ocid1.instance.oc1.." + name)},
			Status: expinfrav1.OCIMachinePoolMachineStatus{Ready: true},
		}
		standard.Set(member, metav1.Condition{Type: clusterv1.ReadyCondition, Status: metav1.ConditionTrue, Reason: clusterv1.ReadyReason})
		return member, owner
	}
	for _, tc := range []struct {
		name         string
		change       func(context.Context, client.Client, *expinfrav1.OCIMachinePoolMachine) error
		cacheUnready bool
		wantStatus   metav1.ConditionStatus
		wantDeletion bool
	}{
		{
			name: "concurrent condition update",
			change: func(ctx context.Context, c client.Client, member *expinfrav1.OCIMachinePoolMachine) error {
				standard.Set(member, metav1.Condition{
					Type: clusterv1.DeletingCondition, Status: metav1.ConditionFalse, Reason: clusterv1.NotDeletingReason,
				})
				return c.Status().Update(ctx, member)
			},
			wantStatus:   metav1.ConditionFalse,
			wantDeletion: true,
		},
		{
			name:         "stale cached readiness",
			cacheUnready: true,
			wantStatus:   metav1.ConditionFalse,
			wantDeletion: true,
		},
		{
			name: "different OCI instance",
			change: func(ctx context.Context, c client.Client, member *expinfrav1.OCIMachinePoolMachine) error {
				member.Spec.OCID = ptr.To("ocid1.instance.oc1..replacement")
				return c.Update(ctx, member)
			},
			wantStatus: metav1.ConditionTrue,
		},
		{
			name: "different machine pool",
			change: func(ctx context.Context, c client.Client, member *expinfrav1.OCIMachinePoolMachine) error {
				member.Labels[clusterv1.MachinePoolNameLabel] = "other-pool"
				return c.Update(ctx, member)
			},
			wantStatus: metav1.ConditionTrue,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			failed, failedOwner := newMember("failed")
			notObserved, notObservedOwner := newMember("not-observed")
			if tc.cacheUnready {
				standard.Set(failed, metav1.Condition{Type: clusterv1.ReadyCondition, Status: metav1.ConditionFalse, Reason: clusterv1.NotReadyReason})
			}
			liveClient := fake.NewClientBuilder().WithScheme(integrationScheme()).
				WithObjects(failed, failedOwner, notObserved, notObservedOwner).
				WithStatusSubresource(failed, notObserved).Build()
			var cached *expinfrav1.OCIMachinePoolMachine
			if tc.cacheUnready {
				g.Expect(liveClient.Get(testContext, client.ObjectKeyFromObject(failed), failed)).To(Succeed())
				cached = failed.DeepCopy()
				standard.Set(failed, metav1.Condition{Type: clusterv1.ReadyCondition, Status: metav1.ConditionTrue, Reason: clusterv1.ReadyReason})
				g.Expect(liveClient.Status().Update(testContext, failed)).To(Succeed())
			}

			conflicts := 0
			c := interceptor.NewClient(liveClient, interceptor.Funcs{
				List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
					if err := c.List(ctx, list, opts...); err != nil {
						return err
					}
					if members, ok := list.(*expinfrav1.OCIMachinePoolMachineList); ok && cached != nil {
						for i := range members.Items {
							if members.Items[i].Name == cached.Name {
								members.Items[i] = *cached.DeepCopy()
							}
						}
					}
					return nil
				},
				SubResourcePatch: func(ctx context.Context, c client.Client, subResource string, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
					if tc.change != nil && subResource == "status" && obj.GetName() == failed.Name && conflicts == 0 {
						latest := &expinfrav1.OCIMachinePoolMachine{}
						if err := c.Get(ctx, client.ObjectKeyFromObject(obj), latest); err != nil {
							return err
						}
						if err := tc.change(ctx, c, latest); err != nil {
							return err
						}
					}
					err := c.SubResource(subResource).Patch(ctx, obj, patch, opts...)
					if apierrors.IsConflict(err) {
						conflicts++
					}
					return err
				},
			})
			logger := klogr.New()
			g.Expect(cloudutil.DeleteOrphanedMachinePoolMachines(testContext, cloudutil.MachineParams{
				Cluster: cluster, MachinePool: pool, Namespace: namespace, Client: c, APIReader: liveClient, Logger: &logger,
				UnavailableMemberOCIDs: []string{*failed.Spec.OCID},
			})).To(Succeed())

			if tc.change == nil {
				g.Expect(conflicts).To(BeZero())
			} else {
				g.Expect(conflicts).To(Equal(1))
			}
			g.Expect(c.Get(testContext, client.ObjectKeyFromObject(failed), failed)).To(Succeed())
			g.Expect(failed.DeletionTimestamp.IsZero()).To(BeTrue())
			g.Expect(failed.Status.Ready).To(BeTrue())
			expectModernHealth(g, failed, clusterv1.ReadyCondition, tc.wantStatus)

			if tc.wantDeletion && tc.change != nil {
				expectModernHealth(g, failed, clusterv1.DeletingCondition, metav1.ConditionFalse)
			}
			g.Expect(c.Get(testContext, client.ObjectKeyFromObject(failedOwner), failedOwner)).To(Succeed())
			g.Expect(failedOwner.DeletionTimestamp.IsZero()).To(Equal(!tc.wantDeletion))
			g.Expect(failedOwner.Finalizers).To(ConsistOf(clusterv1.MachineFinalizer))

			g.Expect(c.Get(testContext, client.ObjectKeyFromObject(notObserved), notObserved)).To(Succeed())
			expectModernHealth(g, notObserved, clusterv1.ReadyCondition, metav1.ConditionTrue)
		})
	}
}

func TestQueuedPoolMemberSkipsConditionsWhenIndividuallyPaused(t *testing.T) {
	for _, name := range []string{"active", "deleting"} {
		t.Run(name, func(t *testing.T) {
			g := NewWithT(t)
			const holdFinalizer = "example.test/hold"
			member := &expinfrav1.OCIMachinePoolMachine{ObjectMeta: metav1.ObjectMeta{
				Name: "paused-member", Namespace: "default",
				Annotations: map[string]string{clusterv1.PausedAnnotation: ""},
				Finalizers:  []string{expinfrav1.MachinePoolMachineFinalizer, holdFinalizer},
			}}
			c := fake.NewClientBuilder().WithScheme(integrationScheme()).
				WithObjects(member).WithStatusSubresource(member).Build()
			if name == "deleting" {
				g.Expect(c.Delete(testContext, member)).To(Succeed())
			}

			key := client.ObjectKeyFromObject(member)
			reconciler := &expcontrollers.OCIMachinePoolMachineReconciler{Client: c}
			_, err := reconciler.Reconcile(testContext, ctrl.Request{NamespacedName: key})
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(c.Get(testContext, key, member)).To(Succeed())
			g.Expect(member.Status.V1Beta2).To(BeNil())
			if name == "deleting" {
				g.Expect(member.Finalizers).To(ConsistOf(holdFinalizer))
			} else {
				g.Expect(member.Finalizers).To(ConsistOf(expinfrav1.MachinePoolMachineFinalizer, holdFinalizer))
			}
		})
	}
}
