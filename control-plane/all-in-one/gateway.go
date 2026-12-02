/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"strings"

	"github.com/dsx-ai-factory/run-ai/control-plane/gateway-hub/pkg/startup"
)

func newGateway(backend routes, keycloakHost string) (http.Handler, error) {
	keycloak, err := url.Parse(keycloakHost)
	if err != nil || keycloak.Host == "" || (keycloak.Scheme != "http" && keycloak.Scheme != "https") {
		return nil, fmt.Errorf("KEYCLOAK_HOST must be an absolute HTTP URL")
	}
	proxy := &httputil.ReverseProxy{Rewrite: func(request *httputil.ProxyRequest) {
		request.SetURL(keycloak)
		request.SetXForwarded()
	}}
	authenticate := startup.Authentication(strings.TrimRight(keycloakHost, "/")+"/auth", os.Getenv("MANAGEMENT_REALM"))
	protected := authenticate(backend)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for name := range r.Header {
			if strings.HasPrefix(strings.ToLower(name), "x-runai-") {
				delete(r.Header, name)
			}
		}
		p := r.URL.Path
		escaped := strings.ToLower(r.URL.EscapedPath())
		if p != "/" && (path.Clean(p) != strings.TrimSuffix(p, "/") || strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%5c")) {
			http.NotFound(w, r)
			return
		}
		switch {
		case keycloakPath(p):
			if strings.HasSuffix(r.URL.Query().Get("client_id"), "workloads_auth") {
				http.NotFound(w, r)
				return
			}
			proxy.ServeHTTP(w, r)
		case discoveryPath(p):
			backend.ServeHTTP(w, r)
		case publicAPI(p), p == "/api/v1/tenants" && r.Method == http.MethodGet:
			protected.ServeHTTP(w, r)
		case backend.frontend != nil:
			backend.frontend.ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
	}), nil
}

func keycloakPath(p string) bool {
	return (strings.HasPrefix(p, "/auth/realms/") || strings.HasPrefix(p, "/auth/resources/")) &&
		!strings.ContainsAny(p, "\\;%") && path.Base(strings.TrimSuffix(p, "/")) != "metrics"
}

func discoveryPath(p string) bool {
	switch p {
	case "/api/v1/config", "/api/v1/login", "/api/v1/token", "/api/v2/token", "/_version", "/api/v1/boot-config",
		"/.well-known/openid-configuration", "/.well-known/oauth-authorization-server":
		return true
	default:
		return false
	}
}

func publicAPI(p string) bool {
	// These API families are exposed by the corresponding control-plane chart routes.
	for _, prefix := range []string{
		"/api/v1/ai-applications", "/api/v1/workloads", "/api/v2/workloads", "/api/v1/workload-types",
		"/api/v1/workload-categories", "/api/v1/workload-priorities", "/api/v1/workload-cluster-priorities",
		"/api/v1/workload-templates", "/api/v1/org-unit", "/api/v1/nodes", "/api/v1/node-pools",
		"/api/v1/network-topologies", "/api/v1/clusters", "/api/v2/clusters", "/api/v1/authorization",
		"/api/v2/authorization", "/api/v1/policy", "/api/v2/policy", "/api/v1/policies", "/api/v1/users",
		"/api/v1/service-accounts", "/api/v1/idps", "/api/v1/me", "/api/v1/security/settings",
		"/api/v1/access-keys", "/api/v1/administration/access-keys", "/api/v1/logout",
		"/api/v1/logo", "/api/v1/notifications/settings", "/api/v1/system-notification", "/api/v1/ui-workloads/settings",
		"/api/v1/ui-appearance/settings", "/api/v1/branding/settings",
		"/api/v1/secrets", "/api/v1/config-maps", "/api/v1/pvcs", "/api/v2/pvcs",
		"/api/v1/storage-class", "/api/v2/storage-class", "/api/v1/device-classes", "/api/v1/resource-claim-templates",
		"/v1/k8s/clusters", "/v1/k8s/setting",
	} {
		if p == prefix || strings.HasPrefix(p, prefix+"/") {
			return true
		}
	}
	return false
}
