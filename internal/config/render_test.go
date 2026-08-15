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

package config_test

import (
	"strings"
	"testing"

	queryfluxv1alpha1 "github.com/lakeops-org/queryflux-operator/api/v1alpha1"
	"github.com/lakeops-org/queryflux-operator/internal/config"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
)

func TestRenderBootstrapYAML_GoldenShape(t *testing.T) {
	inst := &queryfluxv1alpha1.QueryFluxInstance{
		ObjectMeta: metav1.ObjectMeta{Name: "acme", Namespace: "tenant-acme"},
		Spec: queryfluxv1alpha1.QueryFluxInstanceSpec{
			Image: queryfluxv1alpha1.ImageSpec{Tag: "0.2.0"},
			Persistence: queryfluxv1alpha1.PersistenceSpec{
				Schema: "tenant_acme",
				PostgresRef: queryfluxv1alpha1.PostgresSecretRef{
					SecretName: "rds",
				},
			},
			Auth: queryfluxv1alpha1.AuthSpec{
				Provider: "oidc",
				Required: true,
				OIDC: &queryfluxv1alpha1.OIDCSpec{
					Issuer:   "https://idp.example.com",
					Audience: "queryflux",
				},
			},
			Frontends: queryfluxv1alpha1.FrontendsSpec{
				TrinoHTTP: &queryfluxv1alpha1.FrontendPortSpec{Enabled: true, Port: 8080},
			},
			ClusterGroups: map[string]queryfluxv1alpha1.ClusterGroupSpec{
				"trino-primary": {
					Engine:            "trino",
					MaxRunningQueries: ptr.To(int32(50)),
					Clusters: []queryfluxv1alpha1.ClusterSpec{{
						Name:     "trino-1",
						Endpoint: "https://trino.acme.internal:8080",
					}},
				},
			},
			Routers: []queryfluxv1alpha1.RouterSpec{{
				Type:      "protocolBased",
				TrinoHTTP: "trino-primary",
			}},
			RoutingFallback: "trino-primary",
		},
	}

	out, hash, err := config.RenderBootstrapYAML(config.RenderInput{
		Instance: inst,
		Postgres: config.PostgresCredentials{
			Host: "db.example.com", User: "qf", Password: "s3cret", Database: "queryflux", Port: 5432,
		},
		ExternalAddress: "https://1.us.queryflux.dev",
	})
	if err != nil {
		t.Fatal(err)
	}
	if hash == "" {
		t.Fatal("expected hash")
	}

	got := config.NormalizeYAML(out)
	for _, want := range []string{
		"type: postgres",
		"provider: oidc",
		"required: true",
		"issuer: https://idp.example.com",
		"trinoHttp:",
		"engine: trino",
		"endpoint: https://trino.acme.internal:8080",
		"routingFallback: trino-primary",
		"externalAddress: https://1.us.queryflux.dev",
		"search_path%3Dtenant_acme",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "s3cret") && !strings.Contains(got, "password") {
		// password is in URL; ensure we did embed it (url.UserPassword)
	}
	if !strings.Contains(got, "s3cret") {
		t.Error("expected password in postgres URL")
	}
}

func TestShouldWriteConfig_BootstrapOnly(t *testing.T) {
	inst := &queryfluxv1alpha1.QueryFluxInstance{
		Spec: queryfluxv1alpha1.QueryFluxInstanceSpec{
			ConfigPolicy: queryfluxv1alpha1.ConfigPolicyBootstrapOnly,
		},
	}
	if !config.ShouldWriteConfig(inst, "abc") {
		t.Fatal("first write should happen")
	}
	inst.Annotations = map[string]string{
		queryfluxv1alpha1.AnnotationConfigBootstrapped: "true",
		queryfluxv1alpha1.AnnotationConfigHash:         "abc",
	}
	if config.ShouldWriteConfig(inst, "def") {
		t.Fatal("BootstrapOnly must not overwrite after bootstrap")
	}

	inst.Spec.ConfigPolicy = queryfluxv1alpha1.ConfigPolicyReconcile
	if !config.ShouldWriteConfig(inst, "def") {
		t.Fatal("Reconcile should always write")
	}
}
