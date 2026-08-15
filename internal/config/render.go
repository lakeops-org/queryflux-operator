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

package config

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"

	queryfluxv1alpha1 "github.com/lakeops-org/queryflux-operator/api/v1alpha1"
	"gopkg.in/yaml.v3"
)

// PostgresCredentials are values read from the referenced Secret.
type PostgresCredentials struct {
	Host     string
	User     string
	Password string
	Database string
	Port     int32
}

// RenderInput is everything needed to build bootstrap config.yaml.
type RenderInput struct {
	Instance *queryfluxv1alpha1.QueryFluxInstance
	Postgres PostgresCredentials
	// ExternalAddress optional override for queryflux.externalAddress.
	ExternalAddress string
}

// RenderBootstrapYAML produces QueryFlux config.yaml content from the CR.
func RenderBootstrapYAML(in RenderInput) ([]byte, string, error) {
	if in.Instance == nil {
		return nil, "", fmt.Errorf("instance is nil")
	}
	spec := in.Instance.Spec

	pgURL, err := buildPostgresURL(in.Postgres, spec.Persistence.Schema)
	if err != nil {
		return nil, "", err
	}

	adminPort := int32(9000)
	if spec.Frontends.AdminAPI != nil && spec.Frontends.AdminAPI.Port > 0 {
		adminPort = spec.Frontends.AdminAPI.Port
	}

	trinoEnabled := true
	trinoPort := int32(8080)
	if spec.Frontends.TrinoHTTP != nil {
		trinoEnabled = spec.Frontends.TrinoHTTP.Enabled
		if spec.Frontends.TrinoHTTP.Port > 0 {
			trinoPort = spec.Frontends.TrinoHTTP.Port
		}
	}

	external := in.ExternalAddress
	if external == "" {
		external = fmt.Sprintf("http://%s:%d", in.Instance.Name, trinoPort)
	}

	frontends := map[string]interface{}{
		"trinoHttp": map[string]interface{}{
			"enabled": trinoEnabled,
			"port":    trinoPort,
		},
	}
	if f := spec.Frontends.PostgresWire; f != nil && f.Enabled {
		port := f.Port
		if port == 0 {
			port = 5432
		}
		frontends["postgresWire"] = map[string]interface{}{"enabled": true, "port": port}
	}
	if f := spec.Frontends.SnowflakeHTTP; f != nil && f.Enabled {
		port := f.Port
		if port == 0 {
			port = 8443
		}
		frontends["snowflakeHttp"] = map[string]interface{}{"enabled": true, "port": port}
	}
	if f := spec.Frontends.MySQLWire; f != nil && f.Enabled {
		port := f.Port
		if port == 0 {
			port = 3306
		}
		frontends["mysqlWire"] = map[string]interface{}{"enabled": true, "port": port}
	}
	if f := spec.Frontends.FlightSQL; f != nil && f.Enabled {
		port := f.Port
		if port == 0 {
			port = 32010
		}
		frontends["flightSql"] = map[string]interface{}{"enabled": true, "port": port}
	}

	doc := map[string]interface{}{
		"queryflux": map[string]interface{}{
			"externalAddress":          external,
			"shutdownDrainTimeoutSecs": 30,
			"frontends":                frontends,
			"persistence": map[string]interface{}{
				"type": "postgres",
				"url":  pgURL,
			},
			"adminApi": map[string]interface{}{
				"port": adminPort,
			},
		},
	}

	authProvider := spec.Auth.Provider
	if authProvider == "" {
		authProvider = "none"
	}
	auth := map[string]interface{}{
		"provider": authProvider,
		"required": spec.Auth.Required,
	}
	if spec.Auth.OIDC != nil && authProvider == "oidc" {
		oidc := map[string]interface{}{}
		if spec.Auth.OIDC.Issuer != "" {
			oidc["issuer"] = spec.Auth.OIDC.Issuer
		}
		if spec.Auth.OIDC.JWKSUri != "" {
			oidc["jwksUri"] = spec.Auth.OIDC.JWKSUri
		}
		if spec.Auth.OIDC.Audience != "" {
			oidc["audience"] = spec.Auth.OIDC.Audience
		}
		auth["oidc"] = oidc
	}
	doc["auth"] = auth
	doc["authorization"] = map[string]interface{}{"provider": "none"}

	if len(spec.ClusterGroups) > 0 {
		groups := map[string]interface{}{}
		for name, g := range spec.ClusterGroups {
			gm := map[string]interface{}{
				"engine": g.Engine,
			}
			if g.MaxRunningQueries != nil {
				gm["maxRunningQueries"] = *g.MaxRunningQueries
			}
			if g.MaxQueuedQueries != nil {
				gm["maxQueuedQueries"] = *g.MaxQueuedQueries
			}
			clusters := make([]interface{}, 0, len(g.Clusters))
			for _, c := range g.Clusters {
				cm := map[string]interface{}{"name": c.Name}
				if c.Endpoint != "" {
					cm["endpoint"] = c.Endpoint
				}
				for k, v := range c.Extra {
					cm[k] = v
				}
				clusters = append(clusters, cm)
			}
			gm["clusters"] = clusters
			groups[name] = gm
		}
		doc["clusterGroups"] = groups
	}

	if len(spec.Routers) > 0 {
		routers := make([]interface{}, 0, len(spec.Routers))
		for _, r := range spec.Routers {
			rm := map[string]interface{}{"type": r.Type}
			if r.TrinoHTTP != "" {
				rm["trinoHttp"] = r.TrinoHTTP
			}
			if r.SnowflakeHTTP != "" {
				rm["snowflakeHttp"] = r.SnowflakeHTTP
			}
			if r.PostgresWire != "" {
				rm["postgresWire"] = r.PostgresWire
			}
			if r.MySQLWire != "" {
				rm["mysqlWire"] = r.MySQLWire
			}
			if r.FlightSQL != "" {
				rm["flightSql"] = r.FlightSQL
			}
			routers = append(routers, rm)
		}
		doc["routers"] = routers
	}
	if spec.RoutingFallback != "" {
		doc["routingFallback"] = spec.RoutingFallback
	}

	out, err := yaml.Marshal(doc)
	if err != nil {
		return nil, "", fmt.Errorf("marshal config: %w", err)
	}
	sum := sha256.Sum256(out)
	return out, hex.EncodeToString(sum[:]), nil
}

func buildPostgresURL(c PostgresCredentials, schema string) (string, error) {
	if c.Host == "" || c.User == "" {
		return "", fmt.Errorf("postgres host and user are required")
	}
	port := c.Port
	if port == 0 {
		port = 5432
	}
	db := c.Database
	if db == "" {
		db = "queryflux"
	}
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(c.User, c.Password),
		Host:   fmt.Sprintf("%s:%d", c.Host, port),
		Path:   "/" + db,
	}
	q := u.Query()
	if schema != "" {
		// search_path so QueryFlux tables land in the tenant schema when supported
		q.Set("options", fmt.Sprintf("-csearch_path=%s", schema))
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// ShouldWriteConfig returns whether the config Secret content should be updated.
func ShouldWriteConfig(instance *queryfluxv1alpha1.QueryFluxInstance, newHash string) bool {
	policy := instance.Spec.EffectiveConfigPolicy()
	if policy == queryfluxv1alpha1.ConfigPolicyReconcile {
		return true
	}
	// BootstrapOnly: write only if never bootstrapped or hash annotation missing.
	if instance.Annotations == nil {
		return true
	}
	if instance.Annotations[queryfluxv1alpha1.AnnotationConfigBootstrapped] != "true" {
		return true
	}
	// Already bootstrapped — do not overwrite (protects LiveConfig / Studio edits).
	_ = newHash
	return false
}

// RedactPostgresURL replaces password for logs/tests comparisons of structure.
func RedactPostgresURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.User == nil {
		return raw
	}
	u.User = url.UserPassword(u.User.Username(), "***")
	return u.String()
}

// NormalizeYAML trims trailing whitespace for golden comparisons.
func NormalizeYAML(b []byte) string {
	return strings.TrimSpace(string(b)) + "\n"
}
