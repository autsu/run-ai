/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package startup

import (
	"context"

	"github.com/dsx-ai-factory/run-ai/runai-common-packages/config"

	async_events "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/pubsub/async-events"
	tenant_lifecycle "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/pubsub/tenant-lifecycle"

	"github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/database/dao"

	metrics_client "github.com/dsx-ai-factory/run-ai/control-plane/metrics-service/pkg/client"

	identity_manager_client "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/client"
	metric_store "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/business/metric-store"
	tenant_provider "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/business/tenant"

	authorization_client "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client"
	"github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/clients"
	"github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/services"

	"github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/builders"
	tenantbuilder "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/builders/tenant"
	"github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/flows"

	"github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/router"

	internalCache "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/internal/cache"
	internalMocks "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/internal/mocks"
	auth_manager "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/business/authorization"
	tm_config "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/database/postgresdao"
	"github.com/go-chi/chi/v5"
)

type Runtime struct {
	Router     chi.Router
	Subscriber *tenant_lifecycle.TenantLifecycleSubscriber
	bootstrap  func(context.Context)
}

func initStructs() (dao.Tenant, dao.Logo, dao.MetricStore, dao.ProvisioningRun, async_events.TenantPublishServicer) {
	tenantDao := postgresdao.NewTenantDao(internalCache.NewTenantCacheManager())
	logoDao := &postgresdao.Logo{}
	metricStoreDao := &postgresdao.MetricStore{}
	provisioningRunDao := postgresdao.NewProvisioningRunDao()
	tenantPublisher := async_events.NewTenantPublishService()

	return tenantDao, logoDao, metricStoreDao, provisioningRunDao, tenantPublisher
}

func initClients() (identity_manager_client.IIdm, authorization_client.IAuthorizationClient, clients.IBffClient) {
	return identity_manager_client.NewIdmClient(config.Get[*tm_config.Auth]().IdentityServiceUrl),
		authorization_client.NewAuthorizationClient(),
		clients.NewBffClient(config.Get[*tm_config.BffService]().ServiceUrl)
}

func NewServices() Runtime {
	tenantDao, logoDao, metricStoreDao, provisioningRunDao, tenantPublisher := initStructs()
	idpClient, authClient, bffClient := initClients()
	useMocks := config.Get[*tm_config.Configuration]().UseMocks

	metricStoreService := metric_store.NewMetricStoreService(metricStoreDao, tenantDao, metrics_client.GetMetricStoresClient())

	var builder builders.Interface

	if useMocks {
		builder = internalMocks.NewMockBuilder()
		idpClient = internalMocks.NewMockIdmClient()
		bffClient = internalMocks.NewMockBffClient()
	} else {
		builder = tenantbuilder.NewBuilder(metricStoreService)
	}
	tenantProvider := tenant_provider.NewTenantProvider(tenantDao, idpClient, builder)
	scopeValidator := authorization_client.NewScopeValidator()
	authManager := auth_manager.NewAuthManager()

	tenantSubscriber := tenant_lifecycle.NewTenantLifecycleSubscriber(tenantDao, provisioningRunDao, builder)

	// services
	tenantApiServicer := services.NewTenantsApiService(idpClient, tenantProvider, tenantPublisher)
	tenantPublicApiService := services.NewTenantApiService(tenantDao, provisioningRunDao, tenantProvider, scopeValidator, tenantPublisher, authManager)
	internalApiService := services.NewInternalApiService(tenantDao, metricStoreService, tenantProvider, logoDao)
	return Runtime{
		Router:     router.CreateRouter(tenantApiServicer, tenantPublicApiService, internalApiService, logoDao, authManager, bffClient),
		Subscriber: tenantSubscriber,
		bootstrap:  func(ctx context.Context) { runFlows(ctx, idpClient, tenantProvider, authClient) },
	}
}

func (r Runtime) Bootstrap(ctx context.Context) {
	r.bootstrap(ctx)
}

func runFlows(ctx context.Context,
	idpClient identity_manager_client.IIdm,
	tenantProvider tenant_provider.TenantProvider,
	authClient authorization_client.IAuthorizationClient,
) {
	// init flows
	createTenantFlow := flows.NewCreateTenantFlow(tenantProvider)
	createMngTenantFlow := flows.NewCreateMngTenantFlow(tenantProvider, idpClient, authClient)

	// create tenant flow is blocking for server to start
	createTenantFlow.Start(ctx)
	createMngTenantFlow.Start(ctx)
}
