/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package startup

import (
	"context"

	authorization "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-and-policies/clients/policies"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/services"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/settings"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/common/cluster-capabilities/checker"
	globalconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/setting"
)

// InitializeClients configures the production workload manager services.
func InitializeClients() {
	cfg := globalconfig.Get[*config.Services]()
	authorization.Init(&authorization.Config{Url: cfg.AuthorizationUrl})
	services.RegisterSuspendDefCacheStore()
	policies.InitConnection(cfg.PolicyServiceUrl)
	checker.InitClusterCapabilitiesChecker(cfg.ClusterServiceUrl, &checker.ClustersCacheConfig{
		ExpirationSec: cfg.ClusterCacheExpirationSec,
		CleanupSec:    cfg.ClusterCacheCleanupSec,
	}, globalconfig.Get[*logging.Config]().LogLevel)
}

func RegisterSettings(ctx context.Context) error {
	return setting.RegisterForContext[*settings.YamlSubmission](ctx)
}
