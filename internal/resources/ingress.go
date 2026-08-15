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
	"fmt"

	queryfluxv1alpha1 "github.com/lakeops-org/queryflux-operator/api/v1alpha1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/utils/ptr"
)

// Ingress builds an Ingress when enabled and a host is set.
func Ingress(instance *queryfluxv1alpha1.QueryFluxInstance) (*networkingv1.Ingress, error) {
	if !instance.Spec.Ingress.Enabled {
		return nil, nil
	}
	host := instance.Spec.Ingress.Host
	if host == "" {
		return nil, fmt.Errorf("ingress.enabled requires spec.ingress.host")
	}

	pathType := networkingv1.PathTypePrefix
	portName := "trino-http"
	hasTrino := false
	for _, p := range EnabledPorts(instance.Spec) {
		if p.Name == "trino-http" {
			hasTrino = true
			break
		}
	}
	if !hasTrino {
		return nil, fmt.Errorf("ingress requires trinoHttp frontend to be enabled")
	}

	ing := &networkingv1.Ingress{
		ObjectMeta: ObjectMeta(instance, Name(instance)),
		Spec: networkingv1.IngressSpec{
			Rules: []networkingv1.IngressRule{{
				Host: host,
				IngressRuleValue: networkingv1.IngressRuleValue{
					HTTP: &networkingv1.HTTPIngressRuleValue{
						Paths: []networkingv1.HTTPIngressPath{{
							Path:     "/",
							PathType: &pathType,
							Backend: networkingv1.IngressBackend{
								Service: &networkingv1.IngressServiceBackend{
									Name: Name(instance),
									Port: networkingv1.ServiceBackendPort{Name: portName},
								},
							},
						}},
					},
				},
			}},
		},
	}
	if instance.Spec.Ingress.ClassName != "" {
		ing.Spec.IngressClassName = ptr.To(instance.Spec.Ingress.ClassName)
	}
	if len(instance.Spec.Ingress.Annotations) > 0 {
		if ing.Annotations == nil {
			ing.Annotations = map[string]string{}
		}
		for k, v := range instance.Spec.Ingress.Annotations {
			ing.Annotations[k] = v
		}
	}
	for _, tls := range instance.Spec.Ingress.TLS {
		ing.Spec.TLS = append(ing.Spec.TLS, networkingv1.IngressTLS{
			Hosts:      tls.Hosts,
			SecretName: tls.SecretName,
		})
	}
	return ing, nil
}
