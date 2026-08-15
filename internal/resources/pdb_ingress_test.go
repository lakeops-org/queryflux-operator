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

func TestPDB_DefaultOnForHA(t *testing.T) {
	inst := &queryfluxv1alpha1.QueryFluxInstance{
		ObjectMeta: metav1.ObjectMeta{Name: "qf", Namespace: "ns"},
		Spec: queryfluxv1alpha1.QueryFluxInstanceSpec{
			Replicas: ptr.To(int32(2)),
		},
	}
	if resources.PDB(inst) == nil {
		t.Fatal("expected PDB for replicas=2")
	}
}

func TestIngress_RequiresHost(t *testing.T) {
	inst := &queryfluxv1alpha1.QueryFluxInstance{
		ObjectMeta: metav1.ObjectMeta{Name: "qf", Namespace: "ns"},
		Spec: queryfluxv1alpha1.QueryFluxInstanceSpec{
			Ingress: queryfluxv1alpha1.IngressSpec{Enabled: true},
			Frontends: queryfluxv1alpha1.FrontendsSpec{
				TrinoHTTP: &queryfluxv1alpha1.FrontendPortSpec{Enabled: true, Port: 8080},
			},
		},
	}
	if _, err := resources.Ingress(inst); err == nil {
		t.Fatal("expected error without host")
	}
	inst.Spec.Ingress.Host = "qf.example.com"
	ing, err := resources.Ingress(inst)
	if err != nil || ing == nil {
		t.Fatalf("unexpected: %v %#v", err, ing)
	}
}
