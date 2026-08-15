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

package resources_test

import (
	"testing"

	queryfluxv1alpha1 "github.com/lakeops-org/queryflux-operator/api/v1alpha1"
	"github.com/lakeops-org/queryflux-operator/internal/resources"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
)

func TestHPA_NilWhenDisabled(t *testing.T) {
	inst := &queryfluxv1alpha1.QueryFluxInstance{
		ObjectMeta: metav1.ObjectMeta{Name: "qf", Namespace: "ns"},
		Spec:       queryfluxv1alpha1.QueryFluxInstanceSpec{},
	}
	if resources.HPA(inst) != nil {
		t.Fatal("expected nil HPA when disabled")
	}
}

func TestHPA_CreatedWhenEnabled(t *testing.T) {
	inst := &queryfluxv1alpha1.QueryFluxInstance{
		ObjectMeta: metav1.ObjectMeta{Name: "qf", Namespace: "ns"},
		Spec: queryfluxv1alpha1.QueryFluxInstanceSpec{
			Autoscaling: queryfluxv1alpha1.AutoscalingSpec{
				Enabled:                        true,
				MinReplicas:                    ptr.To(int32(2)),
				MaxReplicas:                    ptr.To(int32(8)),
				TargetCPUUtilizationPercentage: ptr.To(int32(70)),
			},
		},
	}
	hpa := resources.HPA(inst)
	if hpa == nil {
		t.Fatal("expected HPA")
	}
	if *hpa.Spec.MinReplicas != 2 || hpa.Spec.MaxReplicas != 8 {
		t.Fatalf("unexpected min/max: %#v %#v", hpa.Spec.MinReplicas, hpa.Spec.MaxReplicas)
	}
	if hpa.Spec.ScaleTargetRef.Name != "qf" {
		t.Fatalf("scale target: %s", hpa.Spec.ScaleTargetRef.Name)
	}
}

func TestDesiredReplicas_OmitWhenHPA(t *testing.T) {
	inst := &queryfluxv1alpha1.QueryFluxInstance{
		Spec: queryfluxv1alpha1.QueryFluxInstanceSpec{
			Replicas:    ptr.To(int32(3)),
			Autoscaling: queryfluxv1alpha1.AutoscalingSpec{Enabled: true},
		},
	}
	if resources.DesiredReplicas(inst) != nil {
		t.Fatal("Deployment replicas must be nil when HPA enabled")
	}
	inst.Spec.Suspend = true
	if *resources.DesiredReplicas(inst) != 0 {
		t.Fatal("suspend should force 0")
	}
}
