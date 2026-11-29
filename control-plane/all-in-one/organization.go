/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"
	"fmt"
	"net/http"

	authorization "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client"
	clusters "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client"
	orgconfig "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/database"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/database/migrations"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/overtime_metrics_writer"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/resources_sync"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/router"
	"github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/services"
	orgsettings "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/settings"
	tenants "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/client"
	workloads "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client"
	datavolumes "github.com/dsx-ai-factory/run-ai/runai-clients/datavolumes-service-client"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	dbconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/s3"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/setting"
	"github.com/go-chi/chi/v5"
)

type organizationService struct {
	runtime       serviceRuntime
	router        chi.Router
	notifications *services.NotificationsApiService
	tenants       tenants.ITenantsManager
	clusters      clusters.IClusterClient
}

func openOrganizationDB(base dbconfig.Config) (*runaidb.Instance, error) {
	return openServiceDB(base, "org-unit-service", orgconfig.Schema, migrations.Up)
}

func newOrganizationService(ctx context.Context, runtime serviceRuntime) (organizationService, error) {
	settingCtx := runtime.context(ctx)
	if err := setting.RegisterForContext[*orgsettings.LimitQuotaOverSubscription](settingCtx); err != nil {
		return organizationService{}, fmt.Errorf("register organization settings: %w", err)
	}
	if err := setting.MigrateForContext[*orgsettings.LimitQuotaOverSubscription](settingCtx); err != nil {
		return organizationService{}, fmt.Errorf("migrate organization settings: %w", err)
	}
	s3.Init(nil)

	cfg := config.Get[*orgconfig.Server]()
	clusterClient := clusters.NewCachedClusterClient(cfg.ClustersServiceUrl)
	tenantClient := tenants.NewTenantsManagerClient(cfg.TenantsManagerUrl)
	notifications := services.NewNotificationsService(clusterClient)
	handler := router.CreateRouterWithNotifications(
		authorization.NewAuthorizationClient(), clusterClient, tenantClient,
		workloads.NewWorkloadsClient(cfg.WorkloadsServiceUrl),
		datavolumes.NewDatavolumesClient(cfg.DatavolumesServiceUrl), notifications,
	)
	return organizationService{
		runtime: runtime, router: scopedRouter{Router: handler, runtime: runtime},
		notifications: notifications, tenants: tenantClient, clusters: clusterClient,
	}, nil
}

func (s organizationService) startHelpers(ctx context.Context) {
	ctx = s.runtime.context(ctx)
	overtime_metrics_writer.InitGoRoutines(ctx, ctx.Done(), s.tenants)
	resources_sync.InitGoRoutines(ctx, ctx.Done(), s.tenants, s.clusters)
	database.InitCleanerWithContext(ctx, ctx.Done())
}

type scopedRouter struct {
	chi.Router
	runtime serviceRuntime
}

func (r scopedRouter) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	r.Router.ServeHTTP(w, req.WithContext(r.runtime.context(req.Context())))
}
