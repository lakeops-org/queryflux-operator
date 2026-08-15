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
	"fmt"
	"net/http"
	"time"

	queryfluxv1alpha1 "github.com/lakeops-org/queryflux-operator/api/v1alpha1"
	"github.com/lakeops-org/queryflux-operator/internal/resources"
)

// probeReadyz GETs the instance admin /readyz via the in-cluster Service DNS name.
func probeReadyz(instance *queryfluxv1alpha1.QueryFluxInstance) error {
	url := resources.AdminAPIEndpoint(instance) + "/readyz"
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("readyz returned HTTP %d", resp.StatusCode)
	}
	return nil
}
