/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"
	"fmt"

	"github.com/dsx-ai-factory/run-ai/control-plane/authorization/generated/pkg/api"
	authcache "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/cache"
	authconfig "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/database/migrations"
	"github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/router"
	"github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/scopes_sync"
	authsettings "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/settings"
	clusters "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client"
	org "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client"
	tenants "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/client"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	dbconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/setting"
	"github.com/go-chi/chi/v5"
)

type authorizationService struct {
	runtime  serviceRuntime
	router   chi.Router
	internal api.InternalAPIServicer
}

func openAuthorizationDB(base dbconfig.Config) (*runaidb.Instance, error) {
	return openServiceDB(base, "authorization", authconfig.AuthorizationDBSchema, migrations.Up)
}

func newAuthorizationService(ctx context.Context, runtime serviceRuntime) (authorizationService, error) {
	ctx = runtime.context(ctx)
	dao.InitStaticPermissionSetsWithContext(ctx)
	dao.InitStaticLegacyRolesWithContext(ctx)
	if err := dao.InitStaticRolesWithContext(ctx); err != nil {
		return authorizationService{}, fmt.Errorf("initialize authorization roles: %w", err)
	}
	if err := setting.RegisterForContext[*authsettings.EnableScopedAuthorization](ctx); err != nil {
		return authorizationService{}, fmt.Errorf("register authorization settings: %w", err)
	}
	if err := setting.MigrateForContext[*authsettings.EnableScopedAuthorization](ctx); err != nil {
		return authorizationService{}, fmt.Errorf("migrate authorization settings: %w", err)
	}
	handler, internal := router.CreateRouterWithManagedEvents()
	return authorizationService{
		runtime: runtime, router: scopedRouter{Router: handler, runtime: runtime}, internal: internal,
	}, nil
}

func (s authorizationService) startHelpers(ctx context.Context) {
	ctx = s.runtime.context(ctx)
	cfg := config.Get[*authconfig.Server]()
	scopes_sync.InitGoRoutines(ctx, ctx.Done(), tenants.NewTenantsManagerClient(cfg.TenantServiceUrl), org.NewOrgUnitClient(cfg.OrgUnitServiceUrl))
	go func() {
		client := clusters.NewClusterClient(cfg.ClusterServiceUrl)
		if err := authcache.InitPendingDeletionCache(ctx, client); err != nil {
			logging.Warnf("initialize authorization pending-deletion cache: %v", err)
		}
	}()
}
