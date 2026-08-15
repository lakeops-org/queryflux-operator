/*
Copyright 2026 The QueryFlux Authors.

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

package resources

import (
	queryfluxv1alpha1 "github.com/lakeops-org/queryflux-operator/api/v1alpha1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/utils/ptr"
)

// HPA builds a HorizontalPodAutoscaler when autoscaling is enabled.
// The operator owns this object; the HPA controller performs continuous scaling.
// Pod restarts are handled by the Deployment, not by HPA or the operator.
func HPA(instance *queryfluxv1alpha1.QueryFluxInstance) *autoscalingv2.HorizontalPodAutoscaler {
	if !instance.Spec.Autoscaling.Enabled || instance.Spec.Suspend {
		return nil
	}

	min := int32(1)
	if instance.Spec.Autoscaling.MinReplicas != nil {
		min = *instance.Spec.Autoscaling.MinReplicas
	}
	max := int32(3)
	if instance.Spec.Autoscaling.MaxReplicas != nil {
		max = *instance.Spec.Autoscaling.MaxReplicas
	}
	cpu := int32(70)
	if instance.Spec.Autoscaling.TargetCPUUtilizationPercentage != nil {
		cpu = *instance.Spec.Autoscaling.TargetCPUUtilizationPercentage
	}

	metrics := []autoscalingv2.MetricSpec{{
		Type: autoscalingv2.ResourceMetricSourceType,
		Resource: &autoscalingv2.ResourceMetricSource{
			Name: corev1.ResourceCPU,
			Target: autoscalingv2.MetricTarget{
				Type:               autoscalingv2.UtilizationMetricType,
				AverageUtilization: ptr.To(cpu),
			},
		},
	}}

	// Optional custom metric (Phase 2 — requires custom metrics API).
	if instance.Spec.Autoscaling.QueueDepthAverageValue != nil && *instance.Spec.Autoscaling.QueueDepthAverageValue != "" {
		metrics = append(metrics, autoscalingv2.MetricSpec{
			Type: autoscalingv2.PodsMetricSourceType,
			Pods: &autoscalingv2.PodsMetricSource{
				Metric: autoscalingv2.MetricIdentifier{
					Name: "queryflux_queued_queries",
				},
				Target: autoscalingv2.MetricTarget{
					Type:         autoscalingv2.AverageValueMetricType,
					AverageValue: resource.NewQuantity(mustParseInt64(*instance.Spec.Autoscaling.QueueDepthAverageValue), resource.DecimalSI),
				},
			},
		})
	}

	return &autoscalingv2.HorizontalPodAutoscaler{
		ObjectMeta: ObjectMeta(instance, Name(instance)),
		Spec: autoscalingv2.HorizontalPodAutoscalerSpec{
			ScaleTargetRef: autoscalingv2.CrossVersionObjectReference{
				APIVersion: "apps/v1",
				Kind:       "Deployment",
				Name:       Name(instance),
			},
			MinReplicas: ptr.To(min),
			MaxReplicas: max,
			Metrics:     metrics,
		},
	}
}

func mustParseInt64(s string) int64 {
	var n int64
	for _, c := range s {
		if c < '0' || c > '9' {
			return 10
		}
		n = n*10 + int64(c-'0')
	}
	if n == 0 {
		return 10
	}
	return n
}
