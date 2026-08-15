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
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// ServiceMonitor builds a monitoring.coreos.com/v1 ServiceMonitor as unstructured.
// Returns nil when disabled.
func ServiceMonitor(instance *queryfluxv1alpha1.QueryFluxInstance) *unstructured.Unstructured {
	smSpec := instance.Spec.Observability.ServiceMonitor
	if !smSpec.Enabled {
		return nil
	}
	interval := smSpec.Interval
	if interval == "" {
		interval = "30s"
	}
	path := smSpec.Path
	if path == "" {
		path = "/metrics"
	}

	labels := Labels(instance)
	for k, v := range smSpec.Labels {
		labels[k] = v
	}

	u := &unstructured.Unstructured{}
	u.SetAPIVersion("monitoring.coreos.com/v1")
	u.SetKind("ServiceMonitor")
	u.SetName(Name(instance))
	u.SetNamespace(instance.Namespace)
	u.SetLabels(labels)

	_ = unstructured.SetNestedMap(u.Object, map[string]interface{}{
		"selector": map[string]interface{}{
			"matchLabels": map[string]interface{}{
				"app.kubernetes.io/name":     "queryflux",
				"app.kubernetes.io/instance": instance.Name,
			},
		},
		"endpoints": []interface{}{
			map[string]interface{}{
				"port":     "admin",
				"path":     path,
				"interval": interval,
			},
		},
	}, "spec")

	return u
}
