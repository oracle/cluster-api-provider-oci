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
	infrav1 "github.com/oracle/cluster-api-provider-oci/api/v1beta3"
	"github.com/oracle/cluster-api-provider-oci/cloud/ociutil"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/util/conditions"
	v1beta1conditions "sigs.k8s.io/cluster-api/util/conditions/deprecated/v1beta1"
)

func TestSetReadySummaryUsesModernComponents(t *testing.T) {
	g := NewWithT(t)
	cluster := &infrav1.OCICluster{ObjectMeta: metav1.ObjectMeta{Generation: 3}}
	componentType := string(infrav1.ClusterReadyCondition)
	v1beta1conditions.MarkFalse(cluster, clusterv1.ReadyCondition, "StaleFailure", clusterv1.ConditionSeverityWarning, "")
	conditions.Set(cluster, metav1.Condition{
		Type: clusterv1.DeletingCondition, Status: metav1.ConditionFalse, Reason: clusterv1.NotDeletingReason,
	})
	g.Expect(ociutil.SetReadySummary(cluster, componentType)).To(Succeed())
	g.Expect(conditions.Get(cluster, clusterv1.ReadyCondition)).To(BeNil())

	conditions.Set(cluster, metav1.Condition{
		Type: componentType, Status: metav1.ConditionTrue, Reason: clusterv1.ReadyReason,
	})
	g.Expect(ociutil.SetReadySummary(cluster, componentType)).To(Succeed())
	ociutil.MirrorModernReady(cluster)
	g.Expect(conditions.IsTrue(cluster, clusterv1.ReadyCondition)).To(BeTrue())
	g.Expect(v1beta1conditions.IsTrue(cluster, clusterv1.ReadyCondition)).To(BeTrue())
	g.Expect(conditions.Get(cluster, clusterv1.ReadyCondition).ObservedGeneration).To(Equal(int64(3)))

	conditions.Set(cluster, metav1.Condition{
		Type:    componentType,
		Status:  metav1.ConditionFalse,
		Reason:  infrav1.VcnReconciliationFailedReason,
		Message: strings.Repeat("x", 32768),
	})
	g.Expect(ociutil.SetReadySummary(cluster, componentType)).To(Succeed())
	g.Expect(conditions.Get(cluster, clusterv1.ReadyCondition)).To(HaveField("Message", HaveLen(32768)))
	g.Expect(conditions.IsFalse(cluster, clusterv1.ReadyCondition)).To(BeTrue())
}

func TestMirrorModernReady(t *testing.T) {
	g := NewWithT(t)
	cluster := &infrav1.OCICluster{}
	v1beta1conditions.MarkTrue(cluster, "OtherReady")
	ociutil.MirrorModernReady(cluster)
	g.Expect(v1beta1conditions.Get(cluster, clusterv1.ReadyCondition)).To(BeNil())

	conditions.Set(cluster, metav1.Condition{
		Type:    clusterv1.ReadyCondition,
		Status:  metav1.ConditionFalse,
		Reason:  strings.Repeat("A", 257),
		Message: strings.Repeat("界", 10241),
	})
	ociutil.MirrorModernReady(cluster)
	ready := v1beta1conditions.Get(cluster, clusterv1.ReadyCondition)
	g.Expect(ready).To(HaveField("Status", corev1.ConditionFalse))
	g.Expect(ready.Reason).To(Equal(clusterv1.NotReadyReason))
	g.Expect(ready.Severity).To(Equal(clusterv1.ConditionSeverityWarning))
	g.Expect(ready.Message).To(Equal(strings.Repeat("界", 10240)))
	g.Expect(v1beta1conditions.IsTrue(cluster, "OtherReady")).To(BeTrue())

	conditions.Set(cluster, metav1.Condition{
		Type: clusterv1.ReadyCondition, Status: metav1.ConditionTrue, Reason: clusterv1.ReadyReason,
	})
	ociutil.MirrorModernReady(cluster)
	g.Expect(v1beta1conditions.IsTrue(cluster, clusterv1.ReadyCondition)).To(BeTrue())
	g.Expect(v1beta1conditions.Get(cluster, clusterv1.ReadyCondition).Severity).To(BeEmpty())
}
