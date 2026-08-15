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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	queryfluxv1alpha1 "github.com/lakeops-org/queryflux-operator/api/v1alpha1"
)

var _ = Describe("QueryFluxInstance Controller", func() {
	Context("When reconciling a resource", func() {
		const resourceName = "test-resource"

		ctx := context.Background()

		typeNamespacedName := types.NamespacedName{
			Name:      resourceName,
			Namespace: "default",
		}

		BeforeEach(func() {
			By("creating the postgres credentials secret")
			pgSecret := &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Name: "test-rds", Namespace: "default"},
				StringData: map[string]string{
					"host":     "postgres.default.svc",
					"user":     "queryflux",
					"password": "test",
				},
			}
			err := k8sClient.Get(ctx, types.NamespacedName{Name: "test-rds", Namespace: "default"}, &corev1.Secret{})
			if err != nil && errors.IsNotFound(err) {
				Expect(k8sClient.Create(ctx, pgSecret)).To(Succeed())
			}

			By("creating the custom resource")
			instance := &queryfluxv1alpha1.QueryFluxInstance{}
			err = k8sClient.Get(ctx, typeNamespacedName, instance)
			if err != nil && errors.IsNotFound(err) {
				resource := &queryfluxv1alpha1.QueryFluxInstance{
					ObjectMeta: metav1.ObjectMeta{
						Name:      resourceName,
						Namespace: "default",
					},
					Spec: queryfluxv1alpha1.QueryFluxInstanceSpec{
						Image: queryfluxv1alpha1.ImageSpec{Tag: "0.2.0"},
						Persistence: queryfluxv1alpha1.PersistenceSpec{
							Schema: "tenant_test",
							PostgresRef: queryfluxv1alpha1.PostgresSecretRef{
								SecretName: "test-rds",
							},
						},
						Frontends: queryfluxv1alpha1.FrontendsSpec{
							TrinoHTTP: &queryfluxv1alpha1.FrontendPortSpec{Enabled: true, Port: 8080},
						},
					},
				}
				Expect(k8sClient.Create(ctx, resource)).To(Succeed())
			}
		})

		AfterEach(func() {
			resource := &queryfluxv1alpha1.QueryFluxInstance{}
			err := k8sClient.Get(ctx, typeNamespacedName, resource)
			Expect(err).NotTo(HaveOccurred())
			By("Cleanup the specific resource instance QueryFluxInstance")
			Expect(k8sClient.Delete(ctx, resource)).To(Succeed())
		})

		It("should successfully reconcile and create owned resources", func() {
			By("Reconciling the created resource")
			controllerReconciler := &QueryFluxInstanceReconciler{
				Client: k8sClient,
				Scheme: k8sClient.Scheme(),
			}

			Eventually(func(g Gomega) {
				_, err := controllerReconciler.Reconcile(ctx, reconcile.Request{
					NamespacedName: typeNamespacedName,
				})
				g.Expect(err).NotTo(HaveOccurred())

				svc := &corev1.Service{}
				g.Expect(k8sClient.Get(ctx, typeNamespacedName, svc)).To(Succeed())

				cfg := &corev1.Secret{}
				g.Expect(k8sClient.Get(ctx, types.NamespacedName{
					Name: resourceName + "-config", Namespace: "default",
				}, cfg)).To(Succeed())
				g.Expect(cfg.Data).To(HaveKey("config.yaml"))
			}, "30s", "500ms").Should(Succeed())
		})
	})
})
