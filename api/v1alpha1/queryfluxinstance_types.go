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

package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

const (
	// ConditionReady is True when the instance Deployment is available.
	ConditionReady = "Ready"
	// ConditionDegraded is True when reconciliation failed or deps are missing.
	ConditionDegraded = "Degraded"
	// ConditionDeploymentReady tracks Deployment availability.
	ConditionDeploymentReady = "DeploymentReady"
	// ConditionPostgresReady tracks postgres Secret validation.
	ConditionPostgresReady = "PostgresReady"
	// ConditionSecretsReady tracks validation of all referenced Secrets.
	ConditionSecretsReady = "SecretsReady"
	// ConditionHealthy is True when admin /readyz succeeds from the operator.
	ConditionHealthy = "Healthy"
	// ConditionIngressReady tracks Ingress when enabled.
	ConditionIngressReady = "IngressReady"

	// ConfigPolicyBootstrapOnly writes config.yaml once; does not overwrite LiveConfig.
	ConfigPolicyBootstrapOnly = "BootstrapOnly"
	// ConfigPolicyReconcile replaces operator-managed config on every reconcile.
	ConfigPolicyReconcile = "Reconcile"

	// FinalizerName is added to QueryFluxInstance for ordered cleanup.
	FinalizerName = "queryflux.dev/finalizer"

	// AnnotationConfigHash stores the hash of the last bootstrapped config.
	AnnotationConfigHash = "queryflux.dev/config-hash"
	// AnnotationConfigBootstrapped marks that bootstrap config was written.
	AnnotationConfigBootstrapped = "queryflux.dev/config-bootstrapped"

	// LabelInstance is set on all owned resources.
	LabelInstance = "queryflux.dev/instance"
	// LabelManagedBy identifies operator-owned objects.
	LabelManagedBy = "app.kubernetes.io/managed-by"
	// ManagedByValue is the managed-by label value.
	ManagedByValue = "queryflux-operator"
)

// TenancyMode selects isolation model.
// +kubebuilder:validation:Enum=dedicated;shared
type TenancyMode string

const (
	TenancyModeDedicated TenancyMode = "dedicated"
	TenancyModeShared    TenancyMode = "shared"
)

// ImageVariant selects the QueryFlux container variant.
// +kubebuilder:validation:Enum=slim;unified
type ImageVariant string

const (
	ImageVariantSlim    ImageVariant = "slim"
	ImageVariantUnified ImageVariant = "unified"
)

// ConfigPolicy controls whether the operator rewrites config.yaml after Ready.
// +kubebuilder:validation:Enum=BootstrapOnly;Reconcile
type ConfigPolicy string

// QueryFluxInstanceSpec defines the desired state of QueryFluxInstance.
type QueryFluxInstanceSpec struct {
	// Suspend scales the Deployment to 0 when true.
	// +optional
	Suspend bool `json:"suspend,omitempty"`

	// Tenancy configures dedicated vs shared mode (v1: dedicated only).
	// +optional
	Tenancy TenancySpec `json:"tenancy,omitempty"`

	// Image pins the QueryFlux container image.
	// +kubebuilder:validation:Required
	Image ImageSpec `json:"image"`

	// Replicas is the desired pod count when autoscaling is disabled.
	// Ignored when Autoscaling.Enabled is true (HPA owns replica count).
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:default=1
	// +optional
	Replicas *int32 `json:"replicas,omitempty"`

	// Autoscaling configures an HPA. When enabled, the operator creates/updates
	// an HPA; the HPA controller (not the operator) scales under load.
	// Pod crashes are always handled by the Deployment, with or without HPA.
	// +optional
	Autoscaling AutoscalingSpec `json:"autoscaling,omitempty"`

	// Persistence references shared Postgres (schema + Secret). Operator does not create RDS.
	// +kubebuilder:validation:Required
	Persistence PersistenceSpec `json:"persistence"`

	// Auth configures QueryFlux authentication in bootstrap config.
	// +optional
	Auth AuthSpec `json:"auth,omitempty"`

	// Frontends enables protocol listeners and ports.
	// +optional
	Frontends FrontendsSpec `json:"frontends,omitempty"`

	// ClusterGroups is bootstrap routing config (engine endpoints).
	// +optional
	ClusterGroups map[string]ClusterGroupSpec `json:"clusterGroups,omitempty"`

	// Routers is bootstrap router chain config.
	// +optional
	Routers []RouterSpec `json:"routers,omitempty"`

	// RoutingFallback is the default cluster group name.
	// +optional
	RoutingFallback string `json:"routingFallback,omitempty"`

	// Ingress exposes HTTP frontends.
	// +optional
	Ingress IngressSpec `json:"ingress,omitempty"`

	// PodDisruptionBudget configures a PDB for safe rollouts / drains.
	// +optional
	PodDisruptionBudget PDBSpec `json:"podDisruptionBudget,omitempty"`

	// Observability configures ServiceMonitor scraping of admin /metrics.
	// +optional
	Observability ObservabilitySpec `json:"observability,omitempty"`

	// Resources for QueryFlux pods.
	// +optional
	Resources *corev1.ResourceRequirements `json:"resources,omitempty"`

	// ConfigPolicy defaults to BootstrapOnly after first successful config write.
	// +kubebuilder:default=BootstrapOnly
	// +optional
	ConfigPolicy ConfigPolicy `json:"configPolicy,omitempty"`

	// AdminCredentialsSecretRef references a Secret with QUERYFLUX_ADMIN_USER / QUERYFLUX_ADMIN_PASSWORD.
	// If empty, the operator creates a Secret with generated credentials.
	// +optional
	AdminCredentialsSecretRef *corev1.LocalObjectReference `json:"adminCredentialsSecretRef,omitempty"`
}

// TenancySpec describes tenancy mode.
type TenancySpec struct {
	// Mode is dedicated (v1) or shared (future).
	// +kubebuilder:default=dedicated
	// +optional
	Mode TenancyMode `json:"mode,omitempty"`

	// DisplayName is a human-readable tenant name.
	// +optional
	DisplayName string `json:"displayName,omitempty"`
}

// ImageSpec pins repository/tag/variant.
type ImageSpec struct {
	// Repository of the QueryFlux image.
	// +kubebuilder:default="ghcr.io/lakeops-org/queryflux"
	// +optional
	Repository string `json:"repository,omitempty"`

	// Tag of the QueryFlux image.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	Tag string `json:"tag"`

	// Variant selects slim (server) or unified (server+studio).
	// +kubebuilder:default=slim
	// +optional
	Variant ImageVariant `json:"variant,omitempty"`

	// PullPolicy for the container.
	// +optional
	PullPolicy corev1.PullPolicy `json:"pullPolicy,omitempty"`
}

// AutoscalingSpec configures HPA ownership.
type AutoscalingSpec struct {
	// Enabled creates an HPA owned by this instance.
	// +optional
	Enabled bool `json:"enabled,omitempty"`

	// MinReplicas for the HPA.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:default=1
	// +optional
	MinReplicas *int32 `json:"minReplicas,omitempty"`

	// MaxReplicas for the HPA.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:default=3
	// +optional
	MaxReplicas *int32 `json:"maxReplicas,omitempty"`

	// TargetCPUUtilizationPercentage for the HPA CPU metric.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=100
	// +kubebuilder:default=70
	// +optional
	TargetCPUUtilizationPercentage *int32 `json:"targetCPUUtilizationPercentage,omitempty"`

	// QueueDepthAverageValue enables a custom metric on queryflux_queued_queries
	// (requires custom metrics API / Prometheus Adapter — Phase 2).
	// +optional
	QueueDepthAverageValue *string `json:"queueDepthAverageValue,omitempty"`
}

// PersistenceSpec references shared Postgres credentials.
type PersistenceSpec struct {
	// Schema name (e.g. tenant_<uuid>) for isolation in the shared database.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	Schema string `json:"schema"`

	// PostgresRef points at a Secret with host/user/password (and optional database key).
	// +kubebuilder:validation:Required
	PostgresRef PostgresSecretRef `json:"postgresRef"`
}

// PostgresSecretRef locates Postgres connection fields in a Secret.
type PostgresSecretRef struct {
	// SecretName in the same namespace.
	// +kubebuilder:validation:Required
	SecretName string `json:"secretName"`

	// HostKey defaults to "host".
	// +kubebuilder:default=host
	// +optional
	HostKey string `json:"hostKey,omitempty"`

	// UserKey defaults to "user".
	// +kubebuilder:default=user
	// +optional
	UserKey string `json:"userKey,omitempty"`

	// PasswordKey defaults to "password".
	// +kubebuilder:default=password
	// +optional
	PasswordKey string `json:"passwordKey,omitempty"`

	// DatabaseKey optional key for database name in the Secret.
	// +optional
	DatabaseKey string `json:"databaseKey,omitempty"`

	// Database name if not taken from the Secret.
	// +kubebuilder:default=queryflux
	// +optional
	Database string `json:"database,omitempty"`

	// Port defaults to 5432.
	// +kubebuilder:default=5432
	// +optional
	Port int32 `json:"port,omitempty"`
}

// AuthSpec configures auth in bootstrap config.yaml.
type AuthSpec struct {
	// Provider: none | oidc | ldap | static
	// +kubebuilder:default=none
	// +optional
	Provider string `json:"provider,omitempty"`

	// Required rejects unauthenticated requests when true.
	// +optional
	Required bool `json:"required,omitempty"`

	// OIDC settings when provider is oidc.
	// +optional
	OIDC *OIDCSpec `json:"oidc,omitempty"`
}

// OIDCSpec holds OIDC issuer settings.
type OIDCSpec struct {
	// Issuer URL.
	// +optional
	Issuer string `json:"issuer,omitempty"`

	// JWKSUri optional explicit JWKS endpoint.
	// +optional
	JWKSUri string `json:"jwksUri,omitempty"`

	// Audience expected in tokens.
	// +optional
	Audience string `json:"audience,omitempty"`

	// ClientIdSecretRef optional client id.
	// +optional
	ClientIdSecretRef *corev1.SecretKeySelector `json:"clientIdSecretRef,omitempty"`

	// ClientSecretSecretRef optional client secret.
	// +optional
	ClientSecretSecretRef *corev1.SecretKeySelector `json:"clientSecretSecretRef,omitempty"`
}

// FrontendsSpec enables protocol listeners.
type FrontendsSpec struct {
	// TrinoHTTP frontend.
	// +optional
	TrinoHTTP *FrontendPortSpec `json:"trinoHttp,omitempty"`

	// AdminAPI is always enabled; port defaults to 9000.
	// +optional
	AdminAPI *FrontendPortSpec `json:"adminApi,omitempty"`

	// PostgresWire frontend.
	// +optional
	PostgresWire *FrontendPortSpec `json:"postgresWire,omitempty"`

	// SnowflakeHTTP frontend.
	// +optional
	SnowflakeHTTP *FrontendPortSpec `json:"snowflakeHttp,omitempty"`

	// MySQLWire frontend.
	// +optional
	MySQLWire *FrontendPortSpec `json:"mysqlWire,omitempty"`

	// FlightSQL frontend.
	// +optional
	FlightSQL *FrontendPortSpec `json:"flightSql,omitempty"`
}

// FrontendPortSpec enables a frontend and sets its port.
type FrontendPortSpec struct {
	// Enabled turns the frontend on.
	// +optional
	Enabled bool `json:"enabled,omitempty"`

	// Port for the listener.
	// +optional
	Port int32 `json:"port,omitempty"`
}

// ClusterGroupSpec describes a routing cluster group.
type ClusterGroupSpec struct {
	// Engine type (trino, duckDb, athena, …).
	// +kubebuilder:validation:Required
	Engine string `json:"engine"`

	// MaxRunningQueries admission limit.
	// +optional
	MaxRunningQueries *int32 `json:"maxRunningQueries,omitempty"`

	// MaxQueuedQueries admission limit.
	// +optional
	MaxQueuedQueries *int32 `json:"maxQueuedQueries,omitempty"`

	// Clusters in this group.
	// +optional
	Clusters []ClusterSpec `json:"clusters,omitempty"`
}

// RouterSpec is one entry in the routing chain.
type RouterSpec struct {
	// Type of router (e.g. protocolBased).
	// +kubebuilder:validation:Required
	Type string `json:"type"`

	// TrinoHTTP maps the trinoHttp frontend to a cluster group name.
	// +optional
	TrinoHTTP string `json:"trinoHttp,omitempty"`

	// SnowflakeHTTP maps snowflakeHttp to a cluster group.
	// +optional
	SnowflakeHTTP string `json:"snowflakeHttp,omitempty"`

	// PostgresWire maps postgresWire to a cluster group.
	// +optional
	PostgresWire string `json:"postgresWire,omitempty"`

	// MySQLWire maps mysqlWire to a cluster group.
	// +optional
	MySQLWire string `json:"mysqlWire,omitempty"`

	// FlightSQL maps flightSql to a cluster group.
	// +optional
	FlightSQL string `json:"flightSql,omitempty"`
}

// ClusterSpec is a single engine endpoint.
type ClusterSpec struct {
	// Name of the cluster.
	// +kubebuilder:validation:Required
	Name string `json:"name"`

	// Endpoint URL.
	// +optional
	Endpoint string `json:"endpoint,omitempty"`

	// AuthSecretRef optional credentials for the engine.
	// +optional
	AuthSecretRef *corev1.LocalObjectReference `json:"authSecretRef,omitempty"`

	// Extra free-form fields forwarded into bootstrap YAML.
	// +optional
	Extra map[string]string `json:"extra,omitempty"`
}

// IngressSpec configures HTTP Ingress.
type IngressSpec struct {
	// Enabled creates an Ingress.
	// +optional
	Enabled bool `json:"enabled,omitempty"`

	// Subdomain prefix; host built as {subdomain}.{platform domainBase} when set.
	// +optional
	Subdomain string `json:"subdomain,omitempty"`

	// Host full override (required when Ingress is enabled unless Subdomain + platform config is used).
	// +optional
	Host string `json:"host,omitempty"`

	// ClassName for the Ingress.
	// +optional
	ClassName string `json:"className,omitempty"`

	// Annotations for the Ingress.
	// +optional
	Annotations map[string]string `json:"annotations,omitempty"`

	// TLSHosts optional TLS hosts (secretName must exist).
	// +optional
	TLS []IngressTLSSpec `json:"tls,omitempty"`
}

// IngressTLSSpec is a TLS block for Ingress.
type IngressTLSSpec struct {
	// Hosts for this TLS secret.
	// +optional
	Hosts []string `json:"hosts,omitempty"`

	// SecretName containing the TLS cert.
	// +kubebuilder:validation:Required
	SecretName string `json:"secretName"`
}

// PDBSpec configures PodDisruptionBudget.
type PDBSpec struct {
	// Enabled creates a PDB (defaults to true when replicas >= 2 or HPA min >= 2).
	// +optional
	Enabled *bool `json:"enabled,omitempty"`

	// MaxUnavailable defaults to 1.
	// +optional
	MaxUnavailable *intstr.IntOrString `json:"maxUnavailable,omitempty"`

	// MinAvailable alternative to MaxUnavailable.
	// +optional
	MinAvailable *intstr.IntOrString `json:"minAvailable,omitempty"`
}

// ObservabilitySpec configures metrics scraping.
type ObservabilitySpec struct {
	// ServiceMonitor creates a monitoring.coreos.com/v1 ServiceMonitor when true.
	// Requires the Prometheus Operator CRDs to be installed in the cluster.
	// +optional
	ServiceMonitor ServiceMonitorSpec `json:"serviceMonitor,omitempty"`
}

// ServiceMonitorSpec configures the ServiceMonitor.
type ServiceMonitorSpec struct {
	// Enabled creates the ServiceMonitor.
	// +optional
	Enabled bool `json:"enabled,omitempty"`

	// Interval scrape interval (e.g. "30s").
	// +kubebuilder:default="30s"
	// +optional
	Interval string `json:"interval,omitempty"`

	// Path defaults to /metrics on the admin port.
	// +kubebuilder:default="/metrics"
	// +optional
	Path string `json:"path,omitempty"`

	// Labels merged onto the ServiceMonitor metadata.
	// +optional
	Labels map[string]string `json:"labels,omitempty"`
}

// QueryFluxInstanceStatus defines the observed state of QueryFluxInstance.
type QueryFluxInstanceStatus struct {
	// Phase is Pending | Provisioning | Ready | Degraded | Failed | Suspended.
	// +optional
	Phase string `json:"phase,omitempty"`

	// Conditions mirror Ready / Degraded / DeploymentReady / PostgresReady / SecretsReady / Healthy / IngressReady.
	// +optional
	// +listType=map
	// +listMapKey=type
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// Endpoints published for clients and status consumers.
	// +optional
	Endpoints InstanceEndpoints `json:"endpoints,omitempty"`

	// ObservedGeneration is the last reconciled generation.
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// Replicas desired from Deployment.
	// +optional
	Replicas int32 `json:"replicas,omitempty"`

	// ReadyReplicas from Deployment status.
	// +optional
	ReadyReplicas int32 `json:"readyReplicas,omitempty"`

	// LastReadyzCheck is when the operator last probed admin /readyz successfully.
	// +optional
	LastReadyzCheck *metav1.Time `json:"lastReadyzCheck,omitempty"`
}

// InstanceEndpoints lists reachable URLs/addresses.
type InstanceEndpoints struct {
	// TrinoHTTP public or cluster endpoint.
	// +optional
	TrinoHTTP string `json:"trinoHttp,omitempty"`

	// AdminAPI cluster-internal endpoint.
	// +optional
	AdminAPI string `json:"adminApi,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Ready",type=string,JSONPath=`.status.conditions[?(@.type=="Ready")].status`
// +kubebuilder:printcolumn:name="Replicas",type=integer,JSONPath=`.status.readyReplicas`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// QueryFluxInstance is the Schema for the queryfluxinstances API.
type QueryFluxInstance struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   QueryFluxInstanceSpec   `json:"spec,omitempty"`
	Status QueryFluxInstanceStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true

// QueryFluxInstanceList contains a list of QueryFluxInstance.
type QueryFluxInstanceList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []QueryFluxInstance `json:"items"`
}

func init() {
	SchemeBuilder.Register(&QueryFluxInstance{}, &QueryFluxInstanceList{})
}

// EffectiveConfigPolicy returns BootstrapOnly when unset.
func (s *QueryFluxInstanceSpec) EffectiveConfigPolicy() ConfigPolicy {
	if s.ConfigPolicy == "" {
		return ConfigPolicyBootstrapOnly
	}
	return s.ConfigPolicy
}

// ImageRef returns repository:tag.
func (i ImageSpec) ImageRef() string {
	repo := i.Repository
	if repo == "" {
		repo = "ghcr.io/lakeops-org/queryflux"
	}
	return repo + ":" + i.Tag
}
