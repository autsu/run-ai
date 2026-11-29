/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"

	"github.com/dsx-ai-factory/run-ai/control-plane/policy-service/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/policy-service/pkg/database/migrations"
	"github.com/dsx-ai-factory/run-ai/control-plane/policy-service/pkg/services"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	dbconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/config"
)

func openPolicyDB(base dbconfig.Config) (*runaidb.Instance, error) {
	return openServiceDB(base, "policy-service", "policies", migrations.Up)
}

func newPolicyService(ctx context.Context, runtime serviceRuntime) scopedRouter {
	ctx = runtime.context(ctx)
	dao.HandleSystemPolicyWithContext(ctx)
	services.HandleSystemMappingWithContext(ctx)
	return scopedRouter{Router: services.CreateRouter(), runtime: runtime}
}
