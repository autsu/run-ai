/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package startup

import (
	"context"
	"errors"
	"fmt"

	authorization_client "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client"
	clustercpconfigprovider "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/business/cluster-cp-config/provider"
	access_control "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/business/cluster-infra/access-control"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/business/cluster-infra/access-control/authn"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/business/cluster-infra/access-control/authz"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/cleaners"
	clients "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/clients/backend"
	workloads_clients "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/clients/workloads"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services"
	status_post_update_handlers "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-config/status-post-update-handlers"
	cluster_delete "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-delete"
	cluster_install "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-installation"
	clusterstatecalculator "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/cluster-state-calculator"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/settings"
	clustersync "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/sync"
	idm_client "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/client"
	org_unit_client "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/client"
	tm_client "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/client/generated"
	runai_config "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/setting"
)

type Runtime struct {
	Services     *services.ClusterServiceServices
	NodepoolSync *clustersync.NodePoolsSync
	Cleaner      *cleaners.ClusterCleaner
}

func (r Runtime) StartHelpers(ctx context.Context) {
	r.NodepoolSync.StartWithContext(ctx)
	r.Cleaner.Init(ctx)
}

func RegisterSettings(ctx context.Context) error {
	return errors.Join(
		setting.RegisterForContext[*settings.EnableAdvancedGPUMetrics](ctx),
		setting.RegisterForContext[*settings.ProjectManualOverQuota](ctx),
		setting.RegisterForContext[*settings.CPUResourcesQuota](ctx),
	)
}

func MigrateSettings(ctx context.Context) error {
	var errs []error
	if err := setting.MigrateForContext[*settings.EnableAdvancedGPUMetrics](ctx); err != nil {
		errs = append(errs, fmt.Errorf("EnableAdvancedGPUMetrics: %w", err))
	}
	if err := setting.MigrateForContext[*settings.ProjectManualOverQuota](ctx); err != nil {
		errs = append(errs, fmt.Errorf("ProjectManualOverQuota: %w", err))
	}
	if err := setting.MigrateForContext[*settings.CPUResourcesQuota](ctx); err != nil {
		errs = append(errs, fmt.Errorf("CPUResourcesQuota: %w", err))
	}
	return errors.Join(errs...)
}

func NewServices() Runtime {
	authConfig := runai_config.Get[*config.Auth]()
	appConfig := runai_config.Get[*config.App]()
	backendConfig := runai_config.Get[*config.Backend]()
	serviceConfig := runai_config.Get[*config.Service]()

	idmClient := idm_client.NewIdmClient(authConfig.IdmServiceUrl)
	orgUnitClient := org_unit_client.NewOrgUnitClient(appConfig.OrgUnitServiceUrl)
	authorizationClient := authorization_client.NewAuthorizationClient()
	tenantSettingsClient := clients.NewTenantSettingsClient(backendConfig.TempBackendSettingsUrl)
	tmClient := tm_client.NewAPIClient(&tm_client.Configuration{
		Servers: tm_client.ServerConfigurations{{URL: appConfig.TenantsManagerServiceUrl}},
	})

	clusterAuthnManager := authn.NewAuthnManager(idmClient)
	clusterAuthzManager := authz.NewAuthzManager(authorizationClient)
	clusterAccessControlManager := access_control.NewClusterAccessControlManager(clusterAuthnManager, clusterAuthzManager)

	healthApiService := services.NewHealthApiService()
	workloadsClient := workloads_clients.NewWorkloadsClient(appConfig.WorkloadsServiceUrl)
	nodesApiService := services.NewNodeService(tenantSettingsClient, workloadsClient)
	nodepoolsApiService := services.NewNodePoolsApiService(tenantSettingsClient, orgUnitClient, authorizationClient)
	nodepoolSync := clustersync.NewNodePoolsSync(nodepoolsApiService)

	clusterDeleter := cluster_delete.NewClusterDeleter(authorizationClient, orgUnitClient, nodepoolsApiService)

	clusterInstaller := cluster_install.NewClusterInstallService(cluster_install.NewHelmActions())
	clustersApiService := services.NewClustersApiService(
		clusterstatecalculator.NewClusterStateCalculator(), idmClient,
		clusterDeleter, clusterInstaller, tmClient, nodepoolsApiService, orgUnitClient,
		clusterAccessControlManager)

	internalApiService := services.NewInternalApiService(clusterAccessControlManager)
	cpConfigProvider := clustercpconfigprovider.NewClusterControlPlaneConfigProvider(clusterAuthnManager, clusterAccessControlManager, tenantSettingsClient, tmClient)
	cpConfigApiService := services.NewControlPlaneConfigApiService(cpConfigProvider)
	postUpdateHandler := status_post_update_handlers.NewCompositeHandler(clusterDeleter)
	clustersApiConfigService := services.NewClusterConfigApiService(postUpdateHandler)
	networkTopologiesService := services.NewNetworkTopologiesApiService()
	settingsApiService := services.NewSettingsService(orgUnitClient)

	clusterCleaner := cleaners.NewClusterCleaner(clusterDeleter,
		serviceConfig.MaxWaitForClusterGracefulDelete,
		serviceConfig.ClusterCleanerRunTiming)

	return Runtime{
		NodepoolSync: nodepoolSync, Cleaner: clusterCleaner,
		Services: &services.ClusterServiceServices{
			HealthApiService:         healthApiService,
			NodesApiService:          nodesApiService,
			NodepoolsApiService:      nodepoolsApiService,
			ClusterDeleter:           clusterDeleter,
			ClusterInstaller:         clusterInstaller,
			ClustersApiService:       clustersApiService,
			InternalApiService:       internalApiService,
			CpConfigProvider:         cpConfigProvider,
			CpConfigApiService:       cpConfigApiService,
			ClustersApiConfigService: clustersApiConfigService,
			NetworkTopologiesService: networkTopologiesService,
			SettingsApiService:       settingsApiService,
		},
	}
}
