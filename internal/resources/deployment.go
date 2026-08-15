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
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/utils/ptr"
)

const (
	configMountPath               = "/etc/queryflux"
	configFileName                = "config.yaml"
	terminationGracePeriodSeconds = int64(45)
)

// PortDef describes a named container/service port.
type PortDef struct {
	Name          string
	ContainerPort int32
	ServicePort   int32
}

// EnabledPorts returns ports from spec.frontends (admin always on).
func EnabledPorts(spec queryfluxv1alpha1.QueryFluxInstanceSpec) []PortDef {
	ports := []PortDef{}

	trinoEnabled := true
	trinoPort := int32(8080)
	if spec.Frontends.TrinoHTTP != nil {
		trinoEnabled = spec.Frontends.TrinoHTTP.Enabled
		if spec.Frontends.TrinoHTTP.Port > 0 {
			trinoPort = spec.Frontends.TrinoHTTP.Port
		}
	}
	if trinoEnabled {
		ports = append(ports, PortDef{Name: "trino-http", ContainerPort: trinoPort, ServicePort: trinoPort})
	}

	adminPort := int32(9000)
	if spec.Frontends.AdminAPI != nil && spec.Frontends.AdminAPI.Port > 0 {
		adminPort = spec.Frontends.AdminAPI.Port
	}
	ports = append(ports, PortDef{Name: "admin", ContainerPort: adminPort, ServicePort: adminPort})

	if f := spec.Frontends.PostgresWire; f != nil && f.Enabled {
		p := f.Port
		if p == 0 {
			p = 5432
		}
		ports = append(ports, PortDef{Name: "postgres-wire", ContainerPort: p, ServicePort: p})
	}
	if f := spec.Frontends.SnowflakeHTTP; f != nil && f.Enabled {
		p := f.Port
		if p == 0 {
			p = 8443
		}
		ports = append(ports, PortDef{Name: "snowflake-http", ContainerPort: p, ServicePort: p})
	}
	if f := spec.Frontends.MySQLWire; f != nil && f.Enabled {
		p := f.Port
		if p == 0 {
			p = 3306
		}
		ports = append(ports, PortDef{Name: "mysql-wire", ContainerPort: p, ServicePort: p})
	}
	if f := spec.Frontends.FlightSQL; f != nil && f.Enabled {
		p := f.Port
		if p == 0 {
			p = 32010
		}
		ports = append(ports, PortDef{Name: "flight-sql", ContainerPort: p, ServicePort: p})
	}
	return ports
}

// DesiredReplicas returns Deployment replicas (nil when HPA owns scaling).
func DesiredReplicas(instance *queryfluxv1alpha1.QueryFluxInstance) *int32 {
	if instance.Spec.Suspend {
		return ptr.To(int32(0))
	}
	if instance.Spec.Autoscaling.Enabled {
		// HPA owns replicas — omit Deployment.spec.replicas
		return nil
	}
	if instance.Spec.Replicas != nil {
		return instance.Spec.Replicas
	}
	return ptr.To(int32(1))
}

// Deployment builds the desired Deployment for the instance.
func Deployment(instance *queryfluxv1alpha1.QueryFluxInstance, adminSecretName, configSecretName, configHash string) *appsv1.Deployment {
	name := Name(instance)
	labels := Labels(instance)
	selector := SelectorLabels(instance)
	ports := EnabledPorts(instance.Spec)

	containerPorts := make([]corev1.ContainerPort, 0, len(ports))
	for _, p := range ports {
		containerPorts = append(containerPorts, corev1.ContainerPort{
			Name:          p.Name,
			ContainerPort: p.ContainerPort,
			Protocol:      corev1.ProtocolTCP,
		})
	}

	pullPolicy := instance.Spec.Image.PullPolicy
	if pullPolicy == "" {
		pullPolicy = corev1.PullIfNotPresent
	}

	res := instance.Spec.Resources
	if res == nil {
		res = &corev1.ResourceRequirements{
			Requests: corev1.ResourceList{
				corev1.ResourceCPU:    resource.MustParse("100m"),
				corev1.ResourceMemory: resource.MustParse("256Mi"),
			},
			Limits: corev1.ResourceList{
				corev1.ResourceMemory: resource.MustParse("1Gi"),
			},
		}
	}

	deploy := &appsv1.Deployment{
		ObjectMeta: ObjectMeta(instance, name),
		Spec: appsv1.DeploymentSpec{
			Replicas: DesiredReplicas(instance),
			Selector: &metav1.LabelSelector{MatchLabels: selector},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: labels,
					Annotations: map[string]string{
						"queryflux.dev/config-hash": configHash,
					},
				},
				Spec: corev1.PodSpec{
					ServiceAccountName:            name,
					TerminationGracePeriodSeconds: ptr.To(terminationGracePeriodSeconds),
					SecurityContext: &corev1.PodSecurityContext{
						RunAsNonRoot: ptr.To(true),
						RunAsUser:    ptr.To(int64(1000)),
						RunAsGroup:   ptr.To(int64(1000)),
						FSGroup:      ptr.To(int64(1000)),
						SeccompProfile: &corev1.SeccompProfile{
							Type: corev1.SeccompProfileTypeRuntimeDefault,
						},
					},
					Containers: []corev1.Container{{
						Name:            "queryflux",
						Image:           instance.Spec.Image.ImageRef(),
						ImagePullPolicy: pullPolicy,
						Args:            []string{"--config", configMountPath + "/" + configFileName},
						Env: []corev1.EnvVar{
							{
								Name: "QUERYFLUX_ADMIN_USER",
								ValueFrom: &corev1.EnvVarSource{
									SecretKeyRef: &corev1.SecretKeySelector{
										LocalObjectReference: corev1.LocalObjectReference{Name: adminSecretName},
										Key:                  "QUERYFLUX_ADMIN_USER",
									},
								},
							},
							{
								Name: "QUERYFLUX_ADMIN_PASSWORD",
								ValueFrom: &corev1.EnvVarSource{
									SecretKeyRef: &corev1.SecretKeySelector{
										LocalObjectReference: corev1.LocalObjectReference{Name: adminSecretName},
										Key:                  "QUERYFLUX_ADMIN_PASSWORD",
									},
								},
							},
							{Name: "TMPDIR", Value: "/tmp"},
						},
						Ports: containerPorts,
						StartupProbe: &corev1.Probe{
							ProbeHandler: corev1.ProbeHandler{
								HTTPGet: &corev1.HTTPGetAction{
									Path: "/readyz",
									Port: intstr.FromString("admin"),
								},
							},
							PeriodSeconds:    5,
							TimeoutSeconds:   2,
							FailureThreshold: 60,
						},
						LivenessProbe: &corev1.Probe{
							ProbeHandler: corev1.ProbeHandler{
								HTTPGet: &corev1.HTTPGetAction{
									Path: "/health",
									Port: intstr.FromString("admin"),
								},
							},
							InitialDelaySeconds: 10,
							PeriodSeconds:       10,
							TimeoutSeconds:      2,
							FailureThreshold:    6,
						},
						ReadinessProbe: &corev1.Probe{
							ProbeHandler: corev1.ProbeHandler{
								HTTPGet: &corev1.HTTPGetAction{
									Path: "/readyz",
									Port: intstr.FromString("admin"),
								},
							},
							InitialDelaySeconds: 3,
							PeriodSeconds:       5,
							TimeoutSeconds:      2,
							FailureThreshold:    6,
						},
						Resources: *res,
						SecurityContext: &corev1.SecurityContext{
							AllowPrivilegeEscalation: ptr.To(false),
							ReadOnlyRootFilesystem:   ptr.To(true),
							RunAsNonRoot:             ptr.To(true),
							RunAsUser:                ptr.To(int64(1000)),
							RunAsGroup:               ptr.To(int64(1000)),
							Capabilities: &corev1.Capabilities{
								Drop: []corev1.Capability{"ALL"},
							},
						},
						VolumeMounts: []corev1.VolumeMount{
							{Name: "queryflux-config", MountPath: configMountPath, ReadOnly: true},
							{Name: "tmp", MountPath: "/tmp"},
						},
					}},
					Volumes: []corev1.Volume{
						{
							Name: "queryflux-config",
							VolumeSource: corev1.VolumeSource{
								Secret: &corev1.SecretVolumeSource{
									SecretName: configSecretName,
									Items: []corev1.KeyToPath{{
										Key:  configFileName,
										Path: configFileName,
									}},
								},
							},
						},
						{
							Name: "tmp",
							VolumeSource: corev1.VolumeSource{
								EmptyDir: &corev1.EmptyDirVolumeSource{},
							},
						},
					},
				},
			},
		},
	}
	return deploy
}

// Service builds the ClusterIP Service.
func Service(instance *queryfluxv1alpha1.QueryFluxInstance) *corev1.Service {
	name := Name(instance)
	ports := EnabledPorts(instance.Spec)
	svcPorts := make([]corev1.ServicePort, 0, len(ports))
	for _, p := range ports {
		svcPorts = append(svcPorts, corev1.ServicePort{
			Name:       p.Name,
			Port:       p.ServicePort,
			TargetPort: intstr.FromString(p.Name),
			Protocol:   corev1.ProtocolTCP,
		})
	}
	return &corev1.Service{
		ObjectMeta: ObjectMeta(instance, name),
		Spec: corev1.ServiceSpec{
			Type:     corev1.ServiceTypeClusterIP,
			Selector: SelectorLabels(instance),
			Ports:    svcPorts,
		},
	}
}

// ServiceAccount for the QueryFlux pods.
func ServiceAccount(instance *queryfluxv1alpha1.QueryFluxInstance) *corev1.ServiceAccount {
	return &corev1.ServiceAccount{
		ObjectMeta:                   ObjectMeta(instance, Name(instance)),
		AutomountServiceAccountToken: ptr.To(false),
	}
}

// ConfigSecret holds bootstrap config.yaml.
func ConfigSecret(instance *queryfluxv1alpha1.QueryFluxInstance, yaml []byte) *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: ObjectMeta(instance, ConfigSecretName(instance)),
		Type:       corev1.SecretTypeOpaque,
		Data: map[string][]byte{
			configFileName: yaml,
		},
	}
}

// AdminSecret holds admin credentials.
func AdminSecret(instance *queryfluxv1alpha1.QueryFluxInstance, user, password string) *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: ObjectMeta(instance, AdminSecretName(instance)),
		Type:       corev1.SecretTypeOpaque,
		StringData: map[string]string{
			"QUERYFLUX_ADMIN_USER":     user,
			"QUERYFLUX_ADMIN_PASSWORD": password,
		},
	}
}

// AdminAPIEndpoint returns cluster-internal admin URL.
func AdminAPIEndpoint(instance *queryfluxv1alpha1.QueryFluxInstance) string {
	port := int32(9000)
	if instance.Spec.Frontends.AdminAPI != nil && instance.Spec.Frontends.AdminAPI.Port > 0 {
		port = instance.Spec.Frontends.AdminAPI.Port
	}
	return fmt.Sprintf("http://%s.%s.svc:%d", Name(instance), instance.Namespace, port)
}

// TrinoHTTPEndpoint returns cluster-internal trino URL when enabled.
func TrinoHTTPEndpoint(instance *queryfluxv1alpha1.QueryFluxInstance) string {
	ports := EnabledPorts(instance.Spec)
	for _, p := range ports {
		if p.Name == "trino-http" {
			return fmt.Sprintf("http://%s.%s.svc:%d", Name(instance), instance.Namespace, p.ServicePort)
		}
	}
	return ""
}
