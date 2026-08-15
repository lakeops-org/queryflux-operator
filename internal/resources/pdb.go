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
	policyv1 "k8s.io/api/policy/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

// PDBEnabled reports whether a PDB should exist.
func PDBEnabled(instance *queryfluxv1alpha1.QueryFluxInstance) bool {
	if instance.Spec.Suspend {
		return false
	}
	if instance.Spec.PodDisruptionBudget.Enabled != nil {
		return *instance.Spec.PodDisruptionBudget.Enabled
	}
	if instance.Spec.Autoscaling.Enabled {
		min := int32(1)
		if instance.Spec.Autoscaling.MinReplicas != nil {
			min = *instance.Spec.Autoscaling.MinReplicas
		}
		return min >= 2
	}
	replicas := int32(1)
	if instance.Spec.Replicas != nil {
		replicas = *instance.Spec.Replicas
	}
	return replicas >= 2
}

// PDB builds a PodDisruptionBudget when enabled.
func PDB(instance *queryfluxv1alpha1.QueryFluxInstance) *policyv1.PodDisruptionBudget {
	if !PDBEnabled(instance) {
		return nil
	}
	pdb := &policyv1.PodDisruptionBudget{
		ObjectMeta: ObjectMeta(instance, Name(instance)),
		Spec: policyv1.PodDisruptionBudgetSpec{
			Selector: &metav1.LabelSelector{MatchLabels: SelectorLabels(instance)},
		},
	}
	spec := instance.Spec.PodDisruptionBudget
	if spec.MinAvailable != nil {
		pdb.Spec.MinAvailable = spec.MinAvailable
	} else if spec.MaxUnavailable != nil {
		pdb.Spec.MaxUnavailable = spec.MaxUnavailable
	} else {
		v := intstr.FromInt32(1)
		pdb.Spec.MaxUnavailable = &v
	}
	return pdb
}
