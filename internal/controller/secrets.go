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

package controller

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"

	queryfluxv1alpha1 "github.com/lakeops-org/queryflux-operator/api/v1alpha1"
)

// validateReferencedSecrets ensures every Secret the CR points at exists with expected keys.
func (r *QueryFluxInstanceReconciler) validateReferencedSecrets(ctx context.Context, instance *queryfluxv1alpha1.QueryFluxInstance) error {
	ref := instance.Spec.Persistence.PostgresRef
	if err := r.requireSecretKeys(ctx, instance.Namespace, ref.SecretName, map[string]string{
		defaultKey(ref.HostKey, "host"):         "host",
		defaultKey(ref.UserKey, "user"):         "user",
		defaultKey(ref.PasswordKey, "password"): "password",
	}); err != nil {
		return fmt.Errorf("persistence.postgresRef: %w", err)
	}

	if instance.Spec.AdminCredentialsSecretRef != nil && instance.Spec.AdminCredentialsSecretRef.Name != "" {
		if err := r.requireSecretKeys(ctx, instance.Namespace, instance.Spec.AdminCredentialsSecretRef.Name, map[string]string{
			"QUERYFLUX_ADMIN_USER":     "admin user",
			"QUERYFLUX_ADMIN_PASSWORD": "admin password",
		}); err != nil {
			return fmt.Errorf("adminCredentialsSecretRef: %w", err)
		}
	}

	if instance.Spec.Auth.OIDC != nil {
		if ref := instance.Spec.Auth.OIDC.ClientIdSecretRef; ref != nil && ref.Name != "" {
			key := ref.Key
			if key == "" {
				key = "client_id"
			}
			if err := r.requireSecretKeys(ctx, instance.Namespace, ref.Name, map[string]string{key: "oidc client id"}); err != nil {
				return fmt.Errorf("auth.oidc.clientIdSecretRef: %w", err)
			}
		}
		if ref := instance.Spec.Auth.OIDC.ClientSecretSecretRef; ref != nil && ref.Name != "" {
			key := ref.Key
			if key == "" {
				key = "client_secret"
			}
			if err := r.requireSecretKeys(ctx, instance.Namespace, ref.Name, map[string]string{key: "oidc client secret"}); err != nil {
				return fmt.Errorf("auth.oidc.clientSecretSecretRef: %w", err)
			}
		}
	}

	for groupName, group := range instance.Spec.ClusterGroups {
		for _, c := range group.Clusters {
			if c.AuthSecretRef == nil || c.AuthSecretRef.Name == "" {
				continue
			}
			secret := &corev1.Secret{}
			if err := r.Get(ctx, types.NamespacedName{Name: c.AuthSecretRef.Name, Namespace: instance.Namespace}, secret); err != nil {
				return fmt.Errorf("clusterGroups[%s].clusters[%s].authSecretRef: %w", groupName, c.Name, err)
			}
		}
	}

	for _, tls := range instance.Spec.Ingress.TLS {
		if tls.SecretName == "" {
			continue
		}
		if err := r.requireSecretKeys(ctx, instance.Namespace, tls.SecretName, map[string]string{
			"tls.crt": "tls cert",
			"tls.key": "tls key",
		}); err != nil {
			return fmt.Errorf("ingress.tls[%s]: %w", tls.SecretName, err)
		}
	}

	return nil
}

func (r *QueryFluxInstanceReconciler) requireSecretKeys(ctx context.Context, namespace, name string, keys map[string]string) error {
	if name == "" {
		return fmt.Errorf("secret name is empty")
	}
	secret := &corev1.Secret{}
	if err := r.Get(ctx, types.NamespacedName{Name: name, Namespace: namespace}, secret); err != nil {
		return fmt.Errorf("secret %q: %w", name, err)
	}
	for key, label := range keys {
		if _, ok := secret.Data[key]; !ok {
			return fmt.Errorf("secret %q missing key %q (%s)", name, key, label)
		}
	}
	return nil
}

func defaultKey(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

// referencedSecretNames returns Secret names this instance depends on (for watches).
func referencedSecretNames(instance *queryfluxv1alpha1.QueryFluxInstance) map[string]struct{} {
	out := map[string]struct{}{}
	if instance.Spec.Persistence.PostgresRef.SecretName != "" {
		out[instance.Spec.Persistence.PostgresRef.SecretName] = struct{}{}
	}
	if instance.Spec.AdminCredentialsSecretRef != nil && instance.Spec.AdminCredentialsSecretRef.Name != "" {
		out[instance.Spec.AdminCredentialsSecretRef.Name] = struct{}{}
	}
	if instance.Spec.Auth.OIDC != nil {
		if r := instance.Spec.Auth.OIDC.ClientIdSecretRef; r != nil && r.Name != "" {
			out[r.Name] = struct{}{}
		}
		if r := instance.Spec.Auth.OIDC.ClientSecretSecretRef; r != nil && r.Name != "" {
			out[r.Name] = struct{}{}
		}
	}
	for _, g := range instance.Spec.ClusterGroups {
		for _, c := range g.Clusters {
			if c.AuthSecretRef != nil && c.AuthSecretRef.Name != "" {
				out[c.AuthSecretRef.Name] = struct{}{}
			}
		}
	}
	for _, tls := range instance.Spec.Ingress.TLS {
		if tls.SecretName != "" {
			out[tls.SecretName] = struct{}{}
		}
	}
	return out
}
