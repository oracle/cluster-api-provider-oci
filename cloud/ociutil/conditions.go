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
	"slices"
	"unicode/utf8"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clusterv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/util/conditions"
	v1beta1conditions "sigs.k8s.io/cluster-api/util/conditions/deprecated/v1beta1"
)

const (
	maxModernConditionMessageLength = 32768
	maxLegacyConditionReasonLength  = 256
	maxLegacyConditionMessageLength = 10240
)

// SetReadySummary calculates native Ready once there is a component observation.
func SetReadySummary(object conditions.Setter, componentTypes ...string) error {
	if !slices.ContainsFunc(componentTypes, func(conditionType string) bool {
		return conditions.Has(object, conditionType)
	}) {
		return nil
	}
	summary, err := conditions.NewSummaryCondition(object, clusterv1.ReadyCondition, conditions.ForConditionTypes(componentTypes))
	if err != nil {
		return err
	}
	summary.Message = truncateConditionMessage(summary.Message, maxModernConditionMessageLength)
	conditions.Set(object, *summary)
	return nil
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
		// CAPI's legacy summary ranks False with empty severity below True.
		legacy.Severity = clusterv1.ConditionSeverityWarning
	}
	if legacy.Reason == "" || len(legacy.Reason) > maxLegacyConditionReasonLength {
		legacy.Reason = fallbackReason
	}
	legacy.Message = truncateConditionMessage(legacy.Message, maxLegacyConditionMessageLength)
	v1beta1conditions.SetWithCustomLastTransitionTime(object, legacy)
}

func truncateConditionMessage(message string, limit int) string {
	if utf8.RuneCountInString(message) > limit {
		return string([]rune(message)[:limit])
	}
	return message
}
