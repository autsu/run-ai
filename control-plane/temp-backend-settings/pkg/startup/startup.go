/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package startup

import (
	authorization_openapi "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client/generated"
	bff_openapi "github.com/dsx-ai-factory/run-ai/control-plane/bff-service/pkg/client/generated"
	cluster_service_client "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client"
	cluster_openapi "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/client/generated"
	idm_openapi "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/client/generated"
	orgunit_openapi "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client/generated"
	"github.com/dsx-ai-factory/run-ai/control-plane/temp-backend-settings/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/temp-backend-settings/pkg/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/temp-backend-settings/pkg/router"
	"github.com/dsx-ai-factory/run-ai/control-plane/temp-backend-settings/pkg/services"
	tm_client "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/client"
	wc_openapi "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/client/generated"
	client_utils "github.com/dsx-ai-factory/run-ai/runai-application-packages/client-utils"
	catalog_openapi "github.com/dsx-ai-factory/run-ai/runai-clients/catalog-service-client/generated"
	dv_openapi "github.com/dsx-ai-factory/run-ai/runai-clients/datavolumes-service-client/generated"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/go-chi/chi/v5"
)

func CreateRouter(svcConfig *config.ServicesConfig, database *runaidb.Instance) (chi.Router, *services.InternalAPIService) {
	clients := initClients(svcConfig)
	settingsDao := dao.NewTenantSettingsDAO()
	if database != nil {
		settingsDao = dao.NewTenantSettingsDAOWithDatabase(database)
	}

	tenantService := services.NewTenantAPIService(services.TenantAPIServiceDeps{
		Clients:        clients,
		SettingsDao:    settingsDao,
		ShowAlphaFlags: svcConfig.ShowAlphaFlags,
	})
	internalService := services.NewInternalAPIService(settingsDao)

	return router.CreateRouter(tenantService, internalService), internalService
}

func initClients(svcConfig *config.ServicesConfig) *services.Clients {
	clusterAPIConfig := cluster_openapi.NewConfiguration()
	clusterAPIConfig.Servers = cluster_openapi.ServerConfigurations{{URL: client_utils.GetInternalUrl(svcConfig.ClusterServiceURL)}}

	idmConfig := idm_openapi.NewConfiguration()
	idmConfig.Servers = idm_openapi.ServerConfigurations{{URL: svcConfig.IdentityManagerURL}}

	bffConfig := bff_openapi.NewConfiguration()
	bffConfig.Servers = bff_openapi.ServerConfigurations{{URL: svcConfig.BffServiceURL}}

	orgUnitConfig := orgunit_openapi.NewConfiguration()
	orgUnitConfig.Servers = orgunit_openapi.ServerConfigurations{{URL: client_utils.GetInternalUrl(svcConfig.OrgUnitServiceURL)}}

	catalogConfig := catalog_openapi.NewConfiguration()
	catalogConfig.Servers = catalog_openapi.ServerConfigurations{{URL: svcConfig.CatalogServiceURL}}

	dvConfig := dv_openapi.NewConfiguration()
	dvConfig.Servers = dv_openapi.ServerConfigurations{{URL: svcConfig.DatavolumesServiceURL}}

	wcConfig := wc_openapi.NewConfiguration()
	wcConfig.Servers = wc_openapi.ServerConfigurations{{URL: svcConfig.WorkloadsServiceURL}}

	authorizationConfig := authorization_openapi.NewConfiguration()
	authorizationConfig.Servers = authorization_openapi.ServerConfigurations{{URL: svcConfig.AuthorizationServiceURL}}

	return &services.Clients{
		ClusterClient:       cluster_service_client.NewClusterClient(svcConfig.ClusterServiceURL),
		ClusterAPIClient:    cluster_openapi.NewAPIClient(clusterAPIConfig),
		TenantMgrClient:     tm_client.NewTenantsManagerClient(svcConfig.TenantManagerURL),
		IdmClient:           idm_openapi.NewAPIClient(idmConfig),
		BffClient:           bff_openapi.NewAPIClient(bffConfig),
		OrgUnitClient:       orgunit_openapi.NewAPIClient(orgUnitConfig),
		CatalogClient:       catalog_openapi.NewAPIClient(catalogConfig),
		DatavolumesClient:   dv_openapi.NewAPIClient(dvConfig),
		WorkloadsClient:     wc_openapi.NewAPIClient(wcConfig),
		AuthorizationClient: authorization_openapi.NewAPIClient(authorizationConfig),
	}
}
