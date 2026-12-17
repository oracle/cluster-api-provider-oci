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

package ociutil

import (
	"regexp"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clusterv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	v1beta1conditions "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions"
	v1beta2conditions "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions/v1beta2"
)

// Match the reason validation in the metav1.Condition CRD schema.
const maxConditionReasonLength = 1024

var conditionReasonPattern = regexp.MustCompile(`^[A-Za-z]([A-Za-z0-9_,:]*[A-Za-z0-9_])?$`)

// MirrorLegacyReady publishes the existing Ready result in the modern condition list.
func MirrorLegacyReady(object interface {
	v1beta1conditions.Getter
	v1beta2conditions.Setter
}) {
	ready := v1beta1conditions.Get(object, clusterv1beta1.ReadyCondition)
	if ready == nil {
		if v1beta2conditions.Has(object, clusterv1.ReadyCondition) {
			v1beta2conditions.Delete(object, clusterv1.ReadyCondition)
		}
		return
	}

	status, reason := metav1.ConditionUnknown, clusterv1.ReadyUnknownReason
	switch metav1.ConditionStatus(ready.Status) {
	case metav1.ConditionTrue:
		status, reason = metav1.ConditionTrue, clusterv1.ReadyReason
	case metav1.ConditionFalse:
		status, reason = metav1.ConditionFalse, clusterv1.NotReadyReason
	}
	if len(ready.Reason) <= maxConditionReasonLength && conditionReasonPattern.MatchString(ready.Reason) {
		reason = ready.Reason
	}
	v1beta2conditions.Set(object, metav1.Condition{
		Type:               clusterv1.ReadyCondition,
		Status:             status,
		Reason:             reason,
		Message:            ready.Message,
		LastTransitionTime: ready.LastTransitionTime,
	})
}
