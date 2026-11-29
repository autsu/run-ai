/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package startup

import (
	"context"
	"errors"
	"fmt"

	audit "github.com/dsx-ai-factory/run-ai/control-plane/audit-service/pkg/client"
	authorization "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/clients/orgunit"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/clients/policies"
	settingsclient "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/clients/settings"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/metrics_exporter"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/metrics_writer"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/notifiy_client"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/services_crud"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/settings"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/watchdog"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/checker"
	globalconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/setting"
)

// InitializeClients configures the production workload services.
func InitializeClients() {
	audit.Init(nil)
	authorization.Init(nil)
	cfg := globalconfig.Get[*config.ServicesConfig]()
	policies.InitConnection(cfg.PolicyServiceUrl)
	orgunit.InitConnection(cfg.OrgUnitUrl)
	checker.InitClusterCapabilitiesChecker(cfg.ClusterServiceUrl, &cfg.ClustersCache, cfg.LogLevel)
}

func InitializePresets(ctx context.Context) {
	services_crud.InitTemplatePresetsWithContext(ctx)
}

func SettingsBackend() setting.BackendClient {
	return settingsclient.NewBackendClient(globalconfig.Get[*config.ServicesConfig]().TempBackendSettingsUrl)
}

func RegisterSettings(ctx context.Context) error {
	return errors.Join(
		setting.RegisterForContext[*settings.EnablePolicies](ctx),
		setting.RegisterForContext[*settings.WorkloadSubmissionV2Enabled](ctx),
		setting.RegisterForContext[*settings.GpuOverProvisioning](ctx),
		setting.RegisterForContext[*settings.ApplicationSubmission](ctx),
		setting.RegisterForContext[*settings.AnyWorkloadSubmissionEnabled](ctx),
	)
}

func MigrateSettings(ctx context.Context) error {
	if err := setting.MigrateForContext[*settings.EnablePolicies](ctx); err != nil {
		return fmt.Errorf("migrate EnablePolicies: %w", err)
	}
	if err := setting.MigrateForContext[*settings.WorkloadSubmissionV2Enabled](ctx); err != nil {
		return fmt.Errorf("migrate WorkloadSubmissionV2Enabled: %w", err)
	}
	if err := setting.MigrateForContext[*settings.GpuOverProvisioning](ctx); err != nil {
		return fmt.Errorf("migrate GpuOverProvisioning: %w", err)
	}
	return nil
}

// StartHelpers starts the original workloads helper jobs with the service context.
func StartHelpers(ctx context.Context) {
	stop := ctx.Done()
	database.InitGoRoutinesWithContext(ctx, stop)
	notifiy_client.InitGoRoutines(ctx, stop)
	watchdog.InitGoRoutinesWithContext(ctx, stop)
	metrics_writer.InitGoRoutines(ctx, stop)
	database.InitCategoryMigratorWithContext(ctx, stop)
	metrics_exporter.InitGoRoutines(ctx)
}
