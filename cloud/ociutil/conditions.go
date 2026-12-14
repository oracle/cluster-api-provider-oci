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
	"unicode/utf8"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/util/conditions"
	v1beta1conditions "sigs.k8s.io/cluster-api/util/conditions/deprecated/v1beta1"
)

// Match the reason validation in the metav1.Condition CRD schema.
const maxConditionReasonLength = 1024

var conditionReasonPattern = regexp.MustCompile(`^[A-Za-z]([A-Za-z0-9_,:]*[A-Za-z0-9_])?$`)

const (
	maxLegacyConditionReasonLength  = 256
	maxLegacyConditionMessageLength = 10240
)

// MirrorLegacyReady publishes the existing Ready result in the modern condition list.
func MirrorLegacyReady(object interface {
	v1beta1conditions.Getter
	conditions.Setter
}) {
	ready := v1beta1conditions.Get(object, clusterv1.ReadyCondition)
	if ready == nil {
		if conditions.Has(object, clusterv1.ReadyCondition) {
			conditions.Delete(object, clusterv1.ReadyCondition)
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
	conditions.Set(object, metav1.Condition{
		Type:               clusterv1.ReadyCondition,
		Status:             status,
		Reason:             reason,
		Message:            ready.Message,
		LastTransitionTime: ready.LastTransitionTime,
	})
}

// MirrorModernReady publishes an observed native Ready result for legacy readers.
func MirrorModernReady(object interface {
	conditions.Getter
	v1beta1conditions.Setter
}) {
	ready := conditions.Get(object, clusterv1.ReadyCondition)
	if ready == nil {
		return
	}
	legacy := &clusterv1.Condition{
		Type:               clusterv1.ReadyCondition,
		Status:             corev1.ConditionStatus(ready.Status),
		Reason:             ready.Reason,
		Message:            ready.Message,
		LastTransitionTime: ready.LastTransitionTime,
	}
	fallbackReason := clusterv1.ReadyUnknownReason
	switch ready.Status {
	case metav1.ConditionTrue:
		fallbackReason = clusterv1.ReadyReason
	case metav1.ConditionFalse:
		fallbackReason = clusterv1.NotReadyReason
		legacy.Severity = clusterv1.ConditionSeverityWarning
	}
	if legacy.Reason == "" || len(legacy.Reason) > maxLegacyConditionReasonLength {
		legacy.Reason = fallbackReason
	}
	if utf8.RuneCountInString(legacy.Message) > maxLegacyConditionMessageLength {
		legacy.Message = string([]rune(legacy.Message)[:maxLegacyConditionMessageLength])
	}
	v1beta1conditions.SetWithCustomLastTransitionTime(object, legacy)
}
