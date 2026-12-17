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
 limitations under the License.
*/

package ociutil_test

import (
	"strings"
	"testing"

	. "github.com/onsi/gomega"
	infrav1 "github.com/oracle/cluster-api-provider-oci/api/v1beta2"
	"github.com/oracle/cluster-api-provider-oci/cloud/ociutil"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	v1beta1conditions "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions"
	v1beta2conditions "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions/v1beta2"
)

func TestMirrorLegacyReady(t *testing.T) {
	g := NewWithT(t)
	cluster := &infrav1.OCICluster{
		ObjectMeta: metav1.ObjectMeta{Generation: 3},
	}
	ociutil.MirrorLegacyReady(cluster)
	g.Expect(cluster.Status.V1Beta2).To(BeNil())

	cases := []struct {
		name       string
		status     corev1.ConditionStatus
		reason     string
		wantReason string
	}{
		{name: "ready without a reason", status: corev1.ConditionTrue, wantReason: clusterv1.ReadyReason},
		{name: "not ready without a reason", status: corev1.ConditionFalse, wantReason: clusterv1.NotReadyReason},
		{name: "unknown without a reason", status: corev1.ConditionUnknown, wantReason: clusterv1.ReadyUnknownReason},
		{
			name: "waiting for bootstrap data", status: corev1.ConditionFalse,
			reason: infrav1.WaitingForBootstrapDataReason, wantReason: infrav1.WaitingForBootstrapDataReason,
		},
		{
			name: "instance provisioning failed", status: corev1.ConditionFalse,
			reason: infrav1.InstanceProvisionFailedReason, wantReason: infrav1.InstanceProvisionFailedReason,
		},
		{
			name: "invalid reason", status: corev1.ConditionFalse,
			reason: "waiting for bootstrap data", wantReason: clusterv1.NotReadyReason,
		},
		{
			name: "oversized reason", status: corev1.ConditionFalse,
			reason: strings.Repeat("A", 1025), wantReason: clusterv1.NotReadyReason,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := NewWithT(t)
			v1beta1conditions.Set(cluster, &clusterv1beta1.Condition{
				Type:    clusterv1beta1.ReadyCondition,
				Status:  tc.status,
				Reason:  tc.reason,
				Message: "Legacy summary",
			})
			ociutil.MirrorLegacyReady(cluster)

			ready := v1beta2conditions.Get(cluster, clusterv1.ReadyCondition)
			g.Expect(ready).NotTo(BeNil())
			g.Expect(ready.Status).To(Equal(metav1.ConditionStatus(tc.status)))
			g.Expect(ready.Reason).To(Equal(tc.wantReason))
			g.Expect(ready.Message).To(Equal("Legacy summary"))
			g.Expect(ready.ObservedGeneration).To(Equal(int64(3)))
		})
	}

	v1beta2conditions.Set(cluster, metav1.Condition{
		Type:   clusterv1.DeletingCondition,
		Status: metav1.ConditionTrue,
		Reason: clusterv1.DeletingReason,
	})
	v1beta1conditions.Delete(cluster, clusterv1beta1.ReadyCondition)
	ociutil.MirrorLegacyReady(cluster)

	g.Expect(v1beta2conditions.Get(cluster, clusterv1.ReadyCondition)).To(BeNil())
	g.Expect(v1beta2conditions.IsTrue(cluster, clusterv1.DeletingCondition)).To(BeTrue())
}
