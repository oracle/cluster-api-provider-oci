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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	. "github.com/onsi/gomega"
	infrav1 "github.com/oracle/cluster-api-provider-oci/api/v1beta2"
	native "github.com/oracle/cluster-api-provider-oci/api/v1beta3"
	"github.com/oracle/cluster-api-provider-oci/cloud/ociutil"
	"github.com/oracle/cluster-api-provider-oci/cloud/scope"
	cloudutil "github.com/oracle/cluster-api-provider-oci/cloud/util"
	"github.com/oracle/cluster-api-provider-oci/controllers"
	expinfrav1 "github.com/oracle/cluster-api-provider-oci/exp/api/v1beta2"
	expnative "github.com/oracle/cluster-api-provider-oci/exp/api/v1beta3"
	expcontrollers "github.com/oracle/cluster-api-provider-oci/exp/controllers"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/record"
	"k8s.io/klog/v2/klogr"
	"k8s.io/utils/ptr"
	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/util/conditions"
	nativeLegacy "sigs.k8s.io/cluster-api/util/conditions/deprecated/v1beta1"
	legacy "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions"
	standard "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions/v1beta2"
	"sigs.k8s.io/cluster-api/util/patch"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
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

func expectReadyMatchesLegacy(g Gomega, object interface {
	legacy.Getter
	standard.Setter
}) {
	ready := legacy.Get(object, clusterv1beta1.ReadyCondition)
	if ready == nil {
		g.Expect(standard.Get(object, clusterv1.ReadyCondition)).To(BeNil())
		return
	}
	expectModernHealth(g, object, clusterv1.ReadyCondition, metav1.ConditionStatus(ready.Status))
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
	// Seed a native milestone that cannot be inferred from the later Ready=true flag.
	key := client.ObjectKeyFromObject(object)
	hub := &native.OCIMachine{}
	g.Expect(c.Get(testContext, key, hub)).To(Succeed())
	beforeMilestone := hub.DeepCopy()
	hub.Status.Initialization.Provisioned = ptr.To(false)
	g.Expect(c.Status().Patch(testContext, hub, client.MergeFrom(beforeMilestone))).To(Succeed())
	g.Expect(c.Get(testContext, client.ObjectKeyFromObject(object), object)).To(Succeed())
	helper, err := patch.NewHelper(hub, c)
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
	nativeLegacy.MarkTrue(hub, native.InstanceReadyCondition)
	conditions.Set(hub, metav1.Condition{
		Type:   string(native.InstanceReadyCondition),
		Status: metav1.ConditionTrue,
		Reason: "Ready",
	})
	conditions.Set(hub, metav1.Condition{
		Type:   "Deleting",
		Status: metav1.ConditionFalse,
		Reason: "NotDeleting",
	})
	g.Expect(ociutil.SetReadySummary(hub, string(native.InstanceReadyCondition))).To(Succeed())
	ociutil.MirrorModernReady(hub)
	g.Expect(helper.Patch(testContext, hub, patch.WithOwnedConditions{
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
		g.Expect(standard.Get(stored, "Ready").ObservedGeneration).To(Equal(hub.Generation))
	}).WithTimeout(10 * time.Second).WithPolling(50 * time.Millisecond).Should(Succeed())
	g.Expect(c.Get(testContext, key, hub)).To(Succeed())
	g.Expect(hub.Status.Initialization.Provisioned).To(Equal(ptr.To(true)))
	g.Expect(nativeLegacy.IsTrue(hub, clusterv1.ReadyCondition)).To(BeTrue())
	g.Expect(hub.Status.Conditions).To(ContainElement(HaveField("Type", "OtherControllerReady")))
	g.Expect(hub.Status.Conditions).To(ContainElement(HaveField("Type", string(infrav1.InstanceReadyCondition))))
}

func TestPoolMemberProducerPersistsObservedReadiness(t *testing.T) {
	g := NewWithT(t)
	c, err := client.NewWithWatch(testEnvironment.Config, client.Options{Scheme: integrationScheme()})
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
		MachinePool:          &clusterv1.MachinePool{ObjectMeta: metav1.ObjectMeta{Name: "workers"}},
		InfraMachinePoolName: pool.Name, InfraMachinePoolKind: "OCIMachinePool",
		InfraMachinePoolUID: pool.UID, Namespace: namespace.Name, Logger: &logger,
		SpecInfraMachines: []expnative.OCIMachinePoolMachine{{
			Spec:   expnative.OCIMachinePoolMachineSpec{OCID: ptr.To("ocid1.instance.oc1..observed"), ProviderID: ptr.To("oci://observed"), InstanceName: ptr.To("observed")},
			Status: expnative.OCIMachinePoolMachineStatus{Initialization: expnative.OCIMachinePoolMachineInitializationStatus{Provisioned: ptr.To(true)}},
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
	g.Expect(standard.Get(member, clusterv1.ReadyCondition)).To(BeNil())

	firstSiblingID := "ocid1.instance.oc1..sibling"
	params.SpecInfraMachines = append(params.SpecInfraMachines, expnative.OCIMachinePoolMachine{
		Spec: expnative.OCIMachinePoolMachineSpec{OCID: ptr.To(firstSiblingID), ProviderID: ptr.To("oci://sibling"), InstanceName: ptr.To("sibling")},
	})
	rejectedField := []byte(`"provisioned":true`)
	writeErr := errors.New("injected member readiness rejection")
	patchAttempts := 0
	rejectingClient := interceptor.NewClient(c, interceptor.Funcs{
		SubResourcePatch: func(ctx context.Context, c client.Client, subresource string, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
			// The native patch helper prepares a status-only object with its key.
			if subresource == "status" && client.ObjectKeyFromObject(obj) == client.ObjectKeyFromObject(member) {
				data, err := patch.Data(obj)
				if err != nil {
					return err
				}
				if bytes.Contains(data, rejectedField) {
					patchAttempts++
					return writeErr
				}
			}
			return c.SubResource(subresource).Patch(ctx, obj, patch, opts...)
		},
	})

	// CAPI can save the condition even when the provisioning milestone write fails.
	// The helper error still stops the loop before sibling creation.
	params.Client = rejectingClient
	g.Expect(cloudutil.CreateMachinePoolMachinesIfNotExists(testContext, params)).To(MatchError(ContainSubstring(writeErr.Error())))
	g.Expect(patchAttempts).To(Equal(1))
	g.Expect(c.Get(testContext, client.ObjectKeyFromObject(member), member)).To(Succeed())
	g.Expect(member.Status.Ready).To(BeFalse())
	expectModernHealth(g, member, clusterv1.ReadyCondition, metav1.ConditionTrue)
	g.Expect(c.List(testContext, list, client.InNamespace(namespace.Name))).To(Succeed())
	g.Expect(list.Items).To(HaveLen(1))

	before := member.DeepCopy()
	standard.Delete(member, clusterv1.ReadyCondition)
	g.Expect(c.Status().Patch(testContext, member, client.MergeFrom(before))).To(Succeed())

	// Rejecting the condition also stops the loop, even if the milestone is saved.
	rejectedField = []byte(`"conditions":`)
	g.Expect(cloudutil.CreateMachinePoolMachinesIfNotExists(testContext, params)).To(MatchError(ContainSubstring(writeErr.Error())))
	g.Expect(patchAttempts).To(Equal(2))
	g.Expect(c.Get(testContext, client.ObjectKeyFromObject(member), member)).To(Succeed())
	g.Expect(member.Status.Ready).To(BeTrue())
	g.Expect(standard.Get(member, clusterv1.ReadyCondition)).To(BeNil())
	g.Expect(c.List(testContext, list, client.InNamespace(namespace.Name))).To(Succeed())
	g.Expect(list.Items).To(HaveLen(1))

	params.Client = c
	g.Expect(cloudutil.CreateMachinePoolMachinesIfNotExists(testContext, params)).To(Succeed())
	g.Expect(c.List(testContext, list, client.InNamespace(namespace.Name))).To(Succeed())
	g.Expect(list.Items).To(HaveLen(2))
	g.Expect(list.Items).To(ContainElement(HaveField("Spec.OCID", ptr.To(firstSiblingID))))
	for i := range list.Items {
		if ptr.Deref(list.Items[i].Spec.OCID, "") == firstSiblingID {
			sibling := list.Items[i].DeepCopy()
			t.Cleanup(func() { deleteAndIgnoreNotFound(t, sibling) })
		}
	}

	nativeMember := &expnative.OCIMachinePoolMachine{}
	g.Expect(c.Get(testContext, client.ObjectKeyFromObject(member), nativeMember)).To(Succeed())
	g.Expect(nativeMember.Status.Initialization.Provisioned).To(Equal(ptr.To(true)))
	beforeInitialization := nativeMember.DeepCopy()
	nativeMember.Status.Initialization.Provisioned = ptr.To(false)
	g.Expect(c.Status().Patch(testContext, nativeMember, client.MergeFrom(beforeInitialization))).To(Succeed())
	for _, ready := range []bool{true, false} {
		params.SpecInfraMachines[0].Status.Initialization.Provisioned = ptr.To(ready)
		g.Expect(cloudutil.CreateMachinePoolMachinesIfNotExists(testContext, params)).To(Succeed())
		g.Expect(c.Get(testContext, client.ObjectKeyFromObject(member), member)).To(Succeed())
		// Legacy readiness records completed provisioning; the condition tracks current health.
		g.Expect(member.Status.Ready).To(BeTrue())
		g.Expect(member.UID).To(Equal(uid))
		g.Expect(member.Spec.ProviderID).To(Equal(ptr.To("oci://observed")))
		g.Expect(c.Get(testContext, client.ObjectKeyFromObject(member), nativeMember)).To(Succeed())
		g.Expect(nativeMember.Status.Initialization.Provisioned).To(Equal(ptr.To(true)))
		status := metav1.ConditionFalse
		if ready {
			status = metav1.ConditionTrue
		}
		expectModernHealth(g, member, "Ready", status)
	}

	// Legacy CAPI readers must report the member as unready even when bootstrap
	// succeeded and the member's provisioning milestone is already true.
	for _, version := range []string{"v1beta2", "v1beta3"} {
		infra := bridgeObject("OCIMachinePoolMachine", version, member.Namespace, member.Name)
		g.Expect(c.Get(testContext, client.ObjectKeyFromObject(member), infra)).To(Succeed())
		ready, err := conditions.UnstructuredGet(infra, clusterv1.ReadyCondition)
		g.Expect(err).NotTo(HaveOccurred())
		g.Expect(ready).To(HaveField("Status", metav1.ConditionFalse), "API version %s", version)
		machine := &clusterv1.Machine{}
		nativeLegacy.MarkTrue(machine, clusterv1.BootstrapReadyV1Beta1Condition)
		nativeLegacy.SetMirror(machine, clusterv1.InfrastructureReadyV1Beta1Condition, nativeLegacy.UnstructuredGetter(infra))
		nativeLegacy.SetSummary(machine, nativeLegacy.WithConditions(
			clusterv1.BootstrapReadyV1Beta1Condition, clusterv1.InfrastructureReadyV1Beta1Condition,
		))
		g.Expect(nativeLegacy.GetSeverity(machine, clusterv1.InfrastructureReadyV1Beta1Condition)).To(Equal(ptr.To(clusterv1.ConditionSeverityWarning)), "API version %s", version)
		g.Expect(nativeLegacy.IsFalse(machine, clusterv1.ReadyV1Beta1Condition)).To(BeTrue(), "API version %s", version)
	}

	// A condition-only failure also stops sibling creation when the milestone was already saved.
	params.SpecInfraMachines[0].Status.Initialization.Provisioned = ptr.To(true)
	laterSiblingID := "ocid1.instance.oc1..later-sibling"
	params.SpecInfraMachines = append(params.SpecInfraMachines, expnative.OCIMachinePoolMachine{
		Spec: expnative.OCIMachinePoolMachineSpec{OCID: ptr.To(laterSiblingID), ProviderID: ptr.To("oci://later-sibling"), InstanceName: ptr.To("later-sibling")},
	})
	params.Client = rejectingClient
	g.Expect(cloudutil.CreateMachinePoolMachinesIfNotExists(testContext, params)).To(MatchError(ContainSubstring(writeErr.Error())))
	g.Expect(patchAttempts).To(Equal(3))
	g.Expect(c.List(testContext, list, client.InNamespace(namespace.Name))).To(Succeed())
	g.Expect(list.Items).To(HaveLen(2))
	g.Expect(c.Get(testContext, client.ObjectKeyFromObject(member), member)).To(Succeed())
	expectModernHealth(g, member, clusterv1.ReadyCondition, metav1.ConditionFalse)

	params.Client = c
	g.Expect(cloudutil.CreateMachinePoolMachinesIfNotExists(testContext, params)).To(Succeed())
	g.Expect(c.List(testContext, list, client.InNamespace(namespace.Name))).To(Succeed())
	g.Expect(list.Items).To(HaveLen(3))
	g.Expect(list.Items).To(ContainElement(HaveField("Spec.OCID", ptr.To(laterSiblingID))))
	for i := range list.Items {
		if ptr.Deref(list.Items[i].Spec.OCID, "") == laterSiblingID {
			sibling := list.Items[i].DeepCopy()
			t.Cleanup(func() { deleteAndIgnoreNotFound(t, sibling) })
		}
	}
	g.Expect(c.Get(testContext, client.ObjectKeyFromObject(member), member)).To(Succeed())
	expectModernHealth(g, member, clusterv1.ReadyCondition, metav1.ConditionTrue)
}

func TestNativePoolReadyRecoversAfterMemberWriteFailure(t *testing.T) {
	g := NewWithT(t)
	fakeOCI.reset()
	fixture := createInstancePoolFixture(t, false, 2)
	c, err := client.NewWithWatch(testEnvironment.Config, client.Options{Scheme: integrationScheme()})
	g.Expect(err).NotTo(HaveOccurred())
	pool := &expnative.OCIMachinePool{}
	poolKey := client.ObjectKeyFromObject(fixture.ociMachinePool)
	g.Expect(c.Get(testContext, poolKey, pool)).To(Succeed())
	pool.Status.Ready = true
	pool.Status.Initialization.Provisioned = ptr.To(true)
	g.Expect(c.Status().Update(testContext, pool)).To(Succeed())
	t.Cleanup(func() {
		g.Expect(c.Get(testContext, poolKey, pool)).To(Succeed())
		before := pool.DeepCopy()
		if controllerutil.RemoveFinalizer(pool, expnative.MachinePoolFinalizer) {
			g.Expect(c.Patch(testContext, pool, client.MergeFrom(before))).To(Succeed())
		}
	})

	member := &expnative.OCIMachinePoolMachine{
		ObjectMeta: metav1.ObjectMeta{
			Name: "existing-member", Namespace: fixture.namespace.Name,
			Labels: map[string]string{
				clusterv1.ClusterNameLabel: fixture.cluster.Name, clusterv1.MachinePoolNameLabel: fixture.machinePool.Name,
			},
		},
		Spec: expnative.OCIMachinePoolMachineSpec{
			OCID: ptr.To("ocid1.instance.oc1..pool-node-1"), ProviderID: ptr.To("oci://pool-node-1"), InstanceName: ptr.To("instance-pool-node-1"),
		},
	}
	g.Expect(c.Create(testContext, member)).To(Succeed())
	member.Status.Initialization.Provisioned = ptr.To(true)
	g.Expect(c.Status().Update(testContext, member)).To(Succeed())
	memberKey := client.ObjectKeyFromObject(member)

	writeErr := errors.New("injected member readiness rejection")
	rejected := false
	reconcileClient := interceptor.NewClient(c, interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if err := c.Get(ctx, key, obj, opts...); err != nil {
				return err
			}
			switch stored := obj.(type) {
			case *clusterv1.Cluster:
				// Keep the cluster paused for the test manager and drive this reconciler directly.
				stored.Spec.Paused = ptr.To(false)
			case *expnative.OCIMachinePool:
				stored.SetGroupVersionKind(expnative.GroupVersion.WithKind("OCIMachinePool"))
			}
			return nil
		},
		SubResourcePatch: func(ctx context.Context, c client.Client, subresource string, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
			if !rejected && subresource == "status" && client.ObjectKeyFromObject(obj) == memberKey {
				rejected = true
				return writeErr
			}
			return c.SubResource(subresource).Patch(ctx, obj, patch, opts...)
		},
	})
	reconciler := &expcontrollers.OCIMachinePoolReconciler{
		Client: reconcileClient, Region: scope.MockTestRegion, ClientProvider: integrationClientProvider,
		Recorder: record.NewFakeRecorder(64),
	}
	request := ctrl.Request{NamespacedName: poolKey}
	_, err = reconciler.Reconcile(testContext, request)
	g.Expect(err).To(MatchError(ContainSubstring(writeErr.Error())))
	g.Expect(rejected).To(BeTrue())
	g.Expect(c.Get(testContext, poolKey, pool)).To(Succeed())
	g.Expect(pool.Status.Ready).To(BeTrue())
	g.Expect(nativeLegacy.Get(pool, clusterv1.ReadyCondition)).To(HaveField("Reason", expnative.FailedToCreateNewMachinesReason))
	g.Expect(conditions.Get(pool, clusterv1.ReadyCondition)).To(HaveField("Reason", expnative.FailedToCreateNewMachinesReason))
	g.Expect(conditions.IsFalse(pool, clusterv1.ReadyCondition)).To(BeTrue())
	legacyView := &expinfrav1.OCIMachinePool{}
	g.Expect(c.Get(testContext, poolKey, legacyView)).To(Succeed())
	g.Expect(legacy.IsFalse(legacyView, clusterv1beta1.ReadyCondition)).To(BeTrue())
	g.Expect(legacy.Get(legacyView, clusterv1beta1.ReadyCondition)).To(HaveField("Severity", clusterv1beta1.ConditionSeverityWarning))

	_, err = reconciler.Reconcile(testContext, request)
	g.Expect(err).NotTo(HaveOccurred())
	members := &expnative.OCIMachinePoolMachineList{}
	g.Expect(c.List(testContext, members, client.InNamespace(pool.Namespace))).To(Succeed())
	g.Expect(members.Items).To(HaveLen(2))
	g.Expect(c.Get(testContext, poolKey, pool)).To(Succeed())
	g.Expect(conditions.IsTrue(pool, clusterv1.ReadyCondition)).To(BeTrue())
	g.Expect(nativeLegacy.IsTrue(pool, clusterv1.ReadyCondition)).To(BeTrue())
	g.Expect(c.Get(testContext, poolKey, legacyView)).To(Succeed())
	g.Expect(legacy.IsTrue(legacyView, clusterv1beta1.ReadyCondition)).To(BeTrue())
	expectReadyMatchesLegacy(g, legacyView)
	g.Expect(pool.Status.Ready).To(BeTrue())
	g.Expect(pool.Status.Initialization.Provisioned).To(Equal(ptr.To(true)))
}

func setLegacyReady(t *testing.T, object client.Object, ready bool) {
	t.Helper()
	setLegacyStatusFlag(t, object, "ready", ready)
}

func setLegacyInitialized(t *testing.T, object client.Object) {
	t.Helper()
	setLegacyStatusFlag(t, object, "initialized", true)
}

func setLegacyStatusFlag(t *testing.T, object client.Object, field string, value bool) {
	t.Helper()
	data, err := json.Marshal(map[string]interface{}{"status": map[string]interface{}{field: value}})
	g := NewWithT(t)
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(testEnvironment.Status().Patch(testContext, object, client.RawPatch(types.MergePatchType, data))).To(Succeed())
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
			stored := &native.OCIMachine{}
			g.Expect(c.Get(testContext, client.ObjectKeyFromObject(object), stored)).To(Succeed())
			g.Expect(stored.Status.Initialization.Provisioned).To(BeNil())
			g.Expect(stored.Status.Deprecated).To(BeNil())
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
