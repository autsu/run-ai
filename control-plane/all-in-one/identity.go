/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"
	"fmt"
	"os"

	clusterconfig "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/config"
	idmconfig "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/database/migrations"
	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/startup"
	tenantconfig "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/config"
	events "github.com/dsx-ai-factory/run-ai/runai-application-packages/async-events"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	dbconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/config"
	"github.com/go-chi/chi/v5"
)

type identityService struct {
	runtime serviceRuntime
	startup startup.Runtime
	router  chi.Router
}

func openIdentityDB(base dbconfig.Config) (*runaidb.Instance, error) {
	return openServiceDB(base, "identity-manager", "identity_manager", migrations.Up)
}

func connectIdentityClients(address string) error {
	identity := *config.Get[*idmconfig.Iam]()
	identity.TenantsManagerUrl = address
	if err := config.Set(&identity); err != nil {
		return fmt.Errorf("configure identity tenant client: %w", err)
	}
	if realmName := os.Getenv("RUNAI_IDENTITY_REALM"); realmName != "" {
		realm := *config.Get[*idmconfig.TenantRealm]()
		realm.Name = realmName
		if err := config.Set(&realm); err != nil {
			return fmt.Errorf("configure identity realm: %w", err)
		}
	}
	cluster := *config.Get[*clusterconfig.Auth]()
	cluster.IdmServiceUrl = address
	if err := config.Set(&cluster); err != nil {
		return fmt.Errorf("configure cluster identity client: %w", err)
	}
	tenant := *config.Get[*tenantconfig.Auth]()
	tenant.IdentityServiceUrl = address
	if err := config.Set(&tenant); err != nil {
		return fmt.Errorf("configure tenant identity client: %w", err)
	}
	return nil
}

func newIdentityService(ctx context.Context, runtime serviceRuntime) (identityService, error) {
	ctx = runtime.context(ctx)
	if err := startup.RegisterSettings(ctx); err != nil {
		return identityService{}, fmt.Errorf("register identity settings: %w", err)
	}
	service, err := startup.Initialize(ctx)
	if err != nil {
		return identityService{}, err
	}
	return identityService{
		runtime: runtime, startup: service, router: scopedRouter{Router: service.Router, runtime: runtime},
	}, nil
}

func (s identityService) handleClusterDelete(ctx context.Context, event *events.ClusterDelete) error {
	if s.startup.ServiceAccounts == nil {
		return nil
	}
	return s.startup.ServiceAccounts.ClusterDeleteCallback(s.runtime.context(ctx), event)
}
