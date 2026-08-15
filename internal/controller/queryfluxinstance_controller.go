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
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	policyv1 "k8s.io/api/policy/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	queryfluxv1alpha1 "github.com/lakeops-org/queryflux-operator/api/v1alpha1"
	qfconfig "github.com/lakeops-org/queryflux-operator/internal/config"
	"github.com/lakeops-org/queryflux-operator/internal/resources"
)

// QueryFluxInstanceReconciler reconciles a QueryFluxInstance object
type QueryFluxInstanceReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=queryflux.dev,resources=queryfluxinstances,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=queryflux.dev,resources=queryfluxinstances/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=queryflux.dev,resources=queryfluxinstances/finalizers,verbs=update
// +kubebuilder:rbac:groups=apps,resources=deployments,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=core,resources=services,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=core,resources=secrets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=core,resources=serviceaccounts,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=autoscaling,resources=horizontalpodautoscalers,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=policy,resources=poddisruptionbudgets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=networking.k8s.io,resources=ingresses,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=monitoring.coreos.com,resources=servicemonitors,verbs=get;list;watch;create;update;patch;delete

// Reconcile moves cluster state toward the QueryFluxInstance spec.
// Deployment recreates crashed pods; HPA scales under load; this loop owns lifecycle of those objects.
func (r *QueryFluxInstanceReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := logf.FromContext(ctx)

	instance := &queryfluxv1alpha1.QueryFluxInstance{}
	if err := r.Get(ctx, req.NamespacedName, instance); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	if !instance.DeletionTimestamp.IsZero() {
		if controllerutil.ContainsFinalizer(instance, queryfluxv1alpha1.FinalizerName) {
			controllerutil.RemoveFinalizer(instance, queryfluxv1alpha1.FinalizerName)
			if err := r.Update(ctx, instance); err != nil {
				return ctrl.Result{}, err
			}
		}
		return ctrl.Result{}, nil
	}

	if !controllerutil.ContainsFinalizer(instance, queryfluxv1alpha1.FinalizerName) {
		controllerutil.AddFinalizer(instance, queryfluxv1alpha1.FinalizerName)
		if err := r.Update(ctx, instance); err != nil {
			return ctrl.Result{}, err
		}
		return ctrl.Result{Requeue: true}, nil
	}

	if err := r.validateReferencedSecrets(ctx, instance); err != nil {
		log.Error(err, "secret validation failed")
		_ = r.patchStatus(ctx, instance, func(s *queryfluxv1alpha1.QueryFluxInstanceStatus) {
			s.Phase = "Degraded"
			setCond(s, queryfluxv1alpha1.ConditionSecretsReady, metav1.ConditionFalse, "SecretMissing", err.Error())
			setCond(s, queryfluxv1alpha1.ConditionPostgresReady, metav1.ConditionFalse, "SecretMissing", err.Error())
			setCond(s, queryfluxv1alpha1.ConditionDegraded, metav1.ConditionTrue, "SecretsInvalid", err.Error())
			setCond(s, queryfluxv1alpha1.ConditionReady, metav1.ConditionFalse, "SecretsInvalid", err.Error())
		})
		return ctrl.Result{RequeueAfter: 30 * time.Second}, nil
	}
	_ = r.patchStatus(ctx, instance, func(s *queryfluxv1alpha1.QueryFluxInstanceStatus) {
		setCond(s, queryfluxv1alpha1.ConditionSecretsReady, metav1.ConditionTrue, "SecretsValid", "all referenced secrets present")
		setCond(s, queryfluxv1alpha1.ConditionPostgresReady, metav1.ConditionTrue, "SecretValid", "postgres credentials secret present")
	})

	pgCreds, err := r.loadPostgresCredentials(ctx, instance)
	if err != nil {
		return ctrl.Result{}, err
	}

	yamlBytes, configHash, err := qfconfig.RenderBootstrapYAML(qfconfig.RenderInput{
		Instance: instance,
		Postgres: pgCreds,
	})
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("render config: %w", err)
	}

	adminSecretName, err := r.ensureAdminSecret(ctx, instance)
	if err != nil {
		return ctrl.Result{}, err
	}

	if err := r.ensureServiceAccount(ctx, instance); err != nil {
		return ctrl.Result{}, err
	}

	if qfconfig.ShouldWriteConfig(instance, configHash) {
		if err := r.ensureConfigSecret(ctx, instance, yamlBytes); err != nil {
			return ctrl.Result{}, err
		}
		if err := r.markConfigBootstrapped(ctx, req.NamespacedName, configHash); err != nil {
			return ctrl.Result{}, err
		}
		if err := r.Get(ctx, req.NamespacedName, instance); err != nil {
			return ctrl.Result{}, err
		}
	}

	if err := r.ensureDeployment(ctx, instance, adminSecretName, resources.ConfigSecretName(instance), configHash); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.ensureService(ctx, instance); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.ensureHPA(ctx, instance); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.ensurePDB(ctx, instance); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.ensureIngress(ctx, instance); err != nil {
		log.Error(err, "ingress reconcile failed")
		_ = r.patchStatus(ctx, instance, func(s *queryfluxv1alpha1.QueryFluxInstanceStatus) {
			setCond(s, queryfluxv1alpha1.ConditionIngressReady, metav1.ConditionFalse, "IngressError", err.Error())
			setCond(s, queryfluxv1alpha1.ConditionDegraded, metav1.ConditionTrue, "IngressError", err.Error())
		})
		return ctrl.Result{RequeueAfter: 30 * time.Second}, nil
	}
	if err := r.ensureServiceMonitor(ctx, instance); err != nil {
		// ServiceMonitor CRD may be absent — log and continue without failing the instance.
		log.Info("servicemonitor reconcile skipped or failed", "error", err.Error())
	}

	deploy := &appsv1.Deployment{}
	if err := r.Get(ctx, types.NamespacedName{Name: resources.Name(instance), Namespace: instance.Namespace}, deploy); err != nil {
		return ctrl.Result{}, err
	}

	ready := deploy.Status.ReadyReplicas
	desired := int32(0)
	if deploy.Spec.Replicas != nil {
		desired = *deploy.Spec.Replicas
	} else {
		desired = deploy.Status.Replicas
	}

	phase := "Provisioning"
	readyCond := metav1.ConditionFalse
	readyReason := "WaitingForPods"
	readyMsg := "waiting for ready replicas"
	healthyCond := metav1.ConditionFalse
	healthyReason := "NotProbed"
	healthyMsg := "waiting for ready pods before probing /readyz"
	var lastReadyz *metav1.Time

	if instance.Spec.Suspend {
		phase = "Suspended"
		readyReason = "Suspended"
		readyMsg = "instance suspended"
		healthyReason = "Suspended"
		healthyMsg = "instance suspended"
	} else if ready > 0 {
		if err := probeReadyz(instance); err != nil {
			log.Info("readyz probe failed", "error", err.Error())
			healthyReason = "ReadyzFailed"
			healthyMsg = err.Error()
			phase = "Provisioning"
			readyReason = "WaitingForReadyz"
			readyMsg = "pods scheduled but admin /readyz not OK yet"
		} else {
			now := metav1.Now()
			lastReadyz = &now
			healthyCond = metav1.ConditionTrue
			healthyReason = "ReadyzOK"
			healthyMsg = "admin /readyz succeeded"
			if desired > 0 && ready >= desired {
				phase = "Ready"
				readyCond = metav1.ConditionTrue
				readyReason = "DeploymentReady"
				readyMsg = "deployment ready and /readyz OK"
			} else {
				phase = "Provisioning"
			}
		}
	}

	trinoEP := resources.TrinoHTTPEndpoint(instance)
	if instance.Spec.Ingress.Enabled && instance.Spec.Ingress.Host != "" {
		scheme := "http"
		if len(instance.Spec.Ingress.TLS) > 0 {
			scheme = "https"
		}
		trinoEP = fmt.Sprintf("%s://%s", scheme, instance.Spec.Ingress.Host)
	}

	err = r.patchStatus(ctx, instance, func(s *queryfluxv1alpha1.QueryFluxInstanceStatus) {
		s.Phase = phase
		s.ObservedGeneration = instance.Generation
		s.Replicas = desired
		s.ReadyReplicas = ready
		s.Endpoints.AdminAPI = resources.AdminAPIEndpoint(instance)
		s.Endpoints.TrinoHTTP = trinoEP
		if lastReadyz != nil {
			s.LastReadyzCheck = lastReadyz
		}
		setCond(s, queryfluxv1alpha1.ConditionDeploymentReady, readyCond, readyReason, readyMsg)
		setCond(s, queryfluxv1alpha1.ConditionHealthy, healthyCond, healthyReason, healthyMsg)
		setCond(s, queryfluxv1alpha1.ConditionReady, readyCond, readyReason, readyMsg)
		if instance.Spec.Ingress.Enabled {
			setCond(s, queryfluxv1alpha1.ConditionIngressReady, metav1.ConditionTrue, "IngressApplied", "ingress reconciled")
		}
		if readyCond == metav1.ConditionTrue {
			setCond(s, queryfluxv1alpha1.ConditionDegraded, metav1.ConditionFalse, "Healthy", "instance ready")
		}
	})
	if err != nil {
		return ctrl.Result{}, err
	}

	if phase != "Ready" && !instance.Spec.Suspend {
		return ctrl.Result{RequeueAfter: 15 * time.Second}, nil
	}
	// Keep probing periodically while Ready so Healthy stays accurate.
	if phase == "Ready" {
		return ctrl.Result{RequeueAfter: 60 * time.Second}, nil
	}
	return ctrl.Result{}, nil
}

func (r *QueryFluxInstanceReconciler) loadPostgresCredentials(ctx context.Context, instance *queryfluxv1alpha1.QueryFluxInstance) (qfconfig.PostgresCredentials, error) {
	ref := instance.Spec.Persistence.PostgresRef
	secret := &corev1.Secret{}
	if err := r.Get(ctx, types.NamespacedName{Name: ref.SecretName, Namespace: instance.Namespace}, secret); err != nil {
		return qfconfig.PostgresCredentials{}, fmt.Errorf("get secret %s: %w", ref.SecretName, err)
	}
	hostKey := ref.HostKey
	if hostKey == "" {
		hostKey = "host"
	}
	userKey := ref.UserKey
	if userKey == "" {
		userKey = "user"
	}
	passKey := ref.PasswordKey
	if passKey == "" {
		passKey = "password"
	}
	host := string(secret.Data[hostKey])
	user := string(secret.Data[userKey])
	pass := string(secret.Data[passKey])
	if host == "" || user == "" {
		return qfconfig.PostgresCredentials{}, fmt.Errorf("secret %s missing %s/%s", ref.SecretName, hostKey, userKey)
	}
	db := ref.Database
	if db == "" {
		db = "queryflux"
	}
	if ref.DatabaseKey != "" {
		if v := string(secret.Data[ref.DatabaseKey]); v != "" {
			db = v
		}
	}
	port := ref.Port
	if port == 0 {
		port = 5432
	}
	return qfconfig.PostgresCredentials{
		Host:     host,
		User:     user,
		Password: pass,
		Database: db,
		Port:     port,
	}, nil
}

func (r *QueryFluxInstanceReconciler) ensureAdminSecret(ctx context.Context, instance *queryfluxv1alpha1.QueryFluxInstance) (string, error) {
	if instance.Spec.AdminCredentialsSecretRef != nil && instance.Spec.AdminCredentialsSecretRef.Name != "" {
		name := instance.Spec.AdminCredentialsSecretRef.Name
		secret := &corev1.Secret{}
		if err := r.Get(ctx, types.NamespacedName{Name: name, Namespace: instance.Namespace}, secret); err != nil {
			return "", fmt.Errorf("admin credentials secret: %w", err)
		}
		return name, nil
	}

	name := resources.AdminSecretName(instance)
	existing := &corev1.Secret{}
	err := r.Get(ctx, types.NamespacedName{Name: name, Namespace: instance.Namespace}, existing)
	if err == nil {
		return name, nil
	}
	if !apierrors.IsNotFound(err) {
		return "", err
	}

	user := "admin"
	pass, err := randomPassword(24)
	if err != nil {
		return "", err
	}
	secret := resources.AdminSecret(instance, user, pass)
	if err := controllerutil.SetControllerReference(instance, secret, r.Scheme); err != nil {
		return "", err
	}
	if err := r.Create(ctx, secret); err != nil {
		return "", err
	}
	return name, nil
}

func (r *QueryFluxInstanceReconciler) ensureConfigSecret(ctx context.Context, instance *queryfluxv1alpha1.QueryFluxInstance, yaml []byte) error {
	desired := resources.ConfigSecret(instance, yaml)
	if err := controllerutil.SetControllerReference(instance, desired, r.Scheme); err != nil {
		return err
	}
	existing := &corev1.Secret{}
	err := r.Get(ctx, types.NamespacedName{Name: desired.Name, Namespace: desired.Namespace}, existing)
	if apierrors.IsNotFound(err) {
		return r.Create(ctx, desired)
	}
	if err != nil {
		return err
	}
	existing.Data = desired.Data
	existing.Labels = desired.Labels
	return r.Update(ctx, existing)
}

func (r *QueryFluxInstanceReconciler) ensureServiceAccount(ctx context.Context, instance *queryfluxv1alpha1.QueryFluxInstance) error {
	desired := resources.ServiceAccount(instance)
	if err := controllerutil.SetControllerReference(instance, desired, r.Scheme); err != nil {
		return err
	}
	existing := &corev1.ServiceAccount{}
	err := r.Get(ctx, types.NamespacedName{Name: desired.Name, Namespace: desired.Namespace}, existing)
	if apierrors.IsNotFound(err) {
		return r.Create(ctx, desired)
	}
	return err
}

func (r *QueryFluxInstanceReconciler) ensureDeployment(ctx context.Context, instance *queryfluxv1alpha1.QueryFluxInstance, adminSecret, configSecret, configHash string) error {
	desired := resources.Deployment(instance, adminSecret, configSecret, configHash)
	if err := controllerutil.SetControllerReference(instance, desired, r.Scheme); err != nil {
		return err
	}
	existing := &appsv1.Deployment{}
	err := r.Get(ctx, types.NamespacedName{Name: desired.Name, Namespace: desired.Namespace}, existing)
	if apierrors.IsNotFound(err) {
		return r.Create(ctx, desired)
	}
	if err != nil {
		return err
	}
	existing.Spec = desired.Spec
	existing.Labels = desired.Labels
	return r.Update(ctx, existing)
}

func (r *QueryFluxInstanceReconciler) ensureService(ctx context.Context, instance *queryfluxv1alpha1.QueryFluxInstance) error {
	desired := resources.Service(instance)
	if err := controllerutil.SetControllerReference(instance, desired, r.Scheme); err != nil {
		return err
	}
	existing := &corev1.Service{}
	err := r.Get(ctx, types.NamespacedName{Name: desired.Name, Namespace: desired.Namespace}, existing)
	if apierrors.IsNotFound(err) {
		return r.Create(ctx, desired)
	}
	if err != nil {
		return err
	}
	existing.Spec.Ports = desired.Spec.Ports
	existing.Spec.Selector = desired.Spec.Selector
	existing.Labels = desired.Labels
	return r.Update(ctx, existing)
}

func (r *QueryFluxInstanceReconciler) ensureHPA(ctx context.Context, instance *queryfluxv1alpha1.QueryFluxInstance) error {
	desired := resources.HPA(instance)
	name := resources.Name(instance)
	existing := &autoscalingv2.HorizontalPodAutoscaler{}
	err := r.Get(ctx, types.NamespacedName{Name: name, Namespace: instance.Namespace}, existing)

	if desired == nil {
		if apierrors.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		return r.Delete(ctx, existing)
	}

	if err := controllerutil.SetControllerReference(instance, desired, r.Scheme); err != nil {
		return err
	}
	if apierrors.IsNotFound(err) {
		return r.Create(ctx, desired)
	}
	if err != nil {
		return err
	}
	existing.Spec = desired.Spec
	existing.Labels = desired.Labels
	return r.Update(ctx, existing)
}

func (r *QueryFluxInstanceReconciler) ensurePDB(ctx context.Context, instance *queryfluxv1alpha1.QueryFluxInstance) error {
	desired := resources.PDB(instance)
	name := resources.Name(instance)
	existing := &policyv1.PodDisruptionBudget{}
	err := r.Get(ctx, types.NamespacedName{Name: name, Namespace: instance.Namespace}, existing)
	if desired == nil {
		if apierrors.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		return r.Delete(ctx, existing)
	}
	if err := controllerutil.SetControllerReference(instance, desired, r.Scheme); err != nil {
		return err
	}
	if apierrors.IsNotFound(err) {
		return r.Create(ctx, desired)
	}
	if err != nil {
		return err
	}
	existing.Spec = desired.Spec
	existing.Labels = desired.Labels
	return r.Update(ctx, existing)
}

func (r *QueryFluxInstanceReconciler) ensureIngress(ctx context.Context, instance *queryfluxv1alpha1.QueryFluxInstance) error {
	desired, err := resources.Ingress(instance)
	if err != nil {
		return err
	}
	name := resources.Name(instance)
	existing := &networkingv1.Ingress{}
	getErr := r.Get(ctx, types.NamespacedName{Name: name, Namespace: instance.Namespace}, existing)
	if desired == nil {
		if apierrors.IsNotFound(getErr) {
			return nil
		}
		if getErr != nil {
			return getErr
		}
		return r.Delete(ctx, existing)
	}
	if err := controllerutil.SetControllerReference(instance, desired, r.Scheme); err != nil {
		return err
	}
	if apierrors.IsNotFound(getErr) {
		return r.Create(ctx, desired)
	}
	if getErr != nil {
		return getErr
	}
	existing.Spec = desired.Spec
	existing.Labels = desired.Labels
	existing.Annotations = desired.Annotations
	return r.Update(ctx, existing)
}

func (r *QueryFluxInstanceReconciler) ensureServiceMonitor(ctx context.Context, instance *queryfluxv1alpha1.QueryFluxInstance) error {
	desired := resources.ServiceMonitor(instance)
	name := resources.Name(instance)
	existing := &unstructured.Unstructured{}
	existing.SetAPIVersion("monitoring.coreos.com/v1")
	existing.SetKind("ServiceMonitor")
	getErr := r.Get(ctx, types.NamespacedName{Name: name, Namespace: instance.Namespace}, existing)
	if desired == nil {
		if apierrors.IsNotFound(getErr) {
			return nil
		}
		if getErr != nil {
			// CRD may not exist
			return nil
		}
		return r.Delete(ctx, existing)
	}
	if err := controllerutil.SetControllerReference(instance, desired, r.Scheme); err != nil {
		return err
	}
	if apierrors.IsNotFound(getErr) {
		return r.Create(ctx, desired)
	}
	if getErr != nil {
		return getErr
	}
	desired.SetResourceVersion(existing.GetResourceVersion())
	return r.Update(ctx, desired)
}

func (r *QueryFluxInstanceReconciler) markConfigBootstrapped(ctx context.Context, key types.NamespacedName, configHash string) error {
	return retryOnConflict(func() error {
		latest := &queryfluxv1alpha1.QueryFluxInstance{}
		if err := r.Get(ctx, key, latest); err != nil {
			return err
		}
		if latest.Annotations == nil {
			latest.Annotations = map[string]string{}
		}
		latest.Annotations[queryfluxv1alpha1.AnnotationConfigHash] = configHash
		latest.Annotations[queryfluxv1alpha1.AnnotationConfigBootstrapped] = "true"
		return r.Update(ctx, latest)
	})
}

func retryOnConflict(fn func() error) error {
	var err error
	for i := 0; i < 5; i++ {
		err = fn()
		if err == nil || !apierrors.IsConflict(err) {
			return err
		}
	}
	return err
}

func (r *QueryFluxInstanceReconciler) patchStatus(ctx context.Context, instance *queryfluxv1alpha1.QueryFluxInstance, mutate func(*queryfluxv1alpha1.QueryFluxInstanceStatus)) error {
	return retryOnConflict(func() error {
		latest := &queryfluxv1alpha1.QueryFluxInstance{}
		if err := r.Get(ctx, types.NamespacedName{Name: instance.Name, Namespace: instance.Namespace}, latest); err != nil {
			return err
		}
		mutate(&latest.Status)
		return r.Status().Update(ctx, latest)
	})
}

func setCond(status *queryfluxv1alpha1.QueryFluxInstanceStatus, condType string, s metav1.ConditionStatus, reason, message string) {
	meta.SetStatusCondition(&status.Conditions, metav1.Condition{
		Type:               condType,
		Status:             s,
		Reason:             reason,
		Message:            message,
		LastTransitionTime: metav1.Now(),
	})
}

func randomPassword(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b)[:n], nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *QueryFluxInstanceReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&queryfluxv1alpha1.QueryFluxInstance{}).
		Owns(&appsv1.Deployment{}).
		Owns(&corev1.Service{}).
		Owns(&corev1.Secret{}).
		Owns(&corev1.ServiceAccount{}).
		Owns(&autoscalingv2.HorizontalPodAutoscaler{}).
		Owns(&policyv1.PodDisruptionBudget{}).
		Owns(&networkingv1.Ingress{}).
		Watches(&corev1.Secret{}, handler.EnqueueRequestsFromMapFunc(r.mapSecretToInstances)).
		Named("queryfluxinstance").
		Complete(r)
}

func (r *QueryFluxInstanceReconciler) mapSecretToInstances(ctx context.Context, obj client.Object) []reconcile.Request {
	secret, ok := obj.(*corev1.Secret)
	if !ok {
		return nil
	}
	list := &queryfluxv1alpha1.QueryFluxInstanceList{}
	if err := r.List(ctx, list, client.InNamespace(secret.GetNamespace())); err != nil {
		return nil
	}
	var reqs []reconcile.Request
	for i := range list.Items {
		inst := &list.Items[i]
		refs := referencedSecretNames(inst)
		if _, hit := refs[secret.Name]; hit {
			reqs = append(reqs, reconcile.Request{
				NamespacedName: types.NamespacedName{Name: inst.Name, Namespace: inst.Namespace},
			})
		}
	}
	return reqs
}
