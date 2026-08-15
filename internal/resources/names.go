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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Name returns the base name for owned resources (same as CR name).
func Name(instance *queryfluxv1alpha1.QueryFluxInstance) string {
	return instance.Name
}

// ConfigSecretName is the bootstrap config.yaml Secret.
func ConfigSecretName(instance *queryfluxv1alpha1.QueryFluxInstance) string {
	return instance.Name + "-config"
}

// AdminSecretName is the admin credentials Secret when operator-managed.
func AdminSecretName(instance *queryfluxv1alpha1.QueryFluxInstance) string {
	return instance.Name + "-admin"
}

// Labels for owned resources.
func Labels(instance *queryfluxv1alpha1.QueryFluxInstance) map[string]string {
	return map[string]string{
		"app.kubernetes.io/name":         "queryflux",
		"app.kubernetes.io/instance":     instance.Name,
		queryfluxv1alpha1.LabelInstance:  instance.Name,
		queryfluxv1alpha1.LabelManagedBy: queryfluxv1alpha1.ManagedByValue,
	}
}

// SelectorLabels for Deployment/Service selectors.
func SelectorLabels(instance *queryfluxv1alpha1.QueryFluxInstance) map[string]string {
	return map[string]string{
		"app.kubernetes.io/name":     "queryflux",
		"app.kubernetes.io/instance": instance.Name,
	}
}

// ObjectMeta for an owned resource.
func ObjectMeta(instance *queryfluxv1alpha1.QueryFluxInstance, name string) metav1.ObjectMeta {
	return metav1.ObjectMeta{
		Name:      name,
		Namespace: instance.Namespace,
		Labels:    Labels(instance),
	}
}
