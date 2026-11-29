/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package startup

import (
	"context"
	"errors"

	"github.com/dsx-ai-factory/run-ai/control-plane/bff-service/internal/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/bff-service/internal/router"
	"github.com/dsx-ai-factory/run-ai/control-plane/bff-service/pkg/settings/branding"
	"github.com/dsx-ai-factory/run-ai/control-plane/bff-service/pkg/settings/notifications"
	uiappearance "github.com/dsx-ai-factory/run-ai/control-plane/bff-service/pkg/settings/ui-appearance"
	uiworkloads "github.com/dsx-ai-factory/run-ai/control-plane/bff-service/pkg/settings/ui-workloads"
	globalconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/setting"
	"github.com/go-chi/chi/v5"
)

func InitConfig() {
	config.InitConfig()
}

func NewRouter() chi.Router {
	return router.CreateRouter(globalconfig.Get[*config.Service](), globalconfig.Get[*config.BootConfig]())
}

func RegisterSettings(ctx context.Context) error {
	return errors.Join(
		setting.RegisterForContext[*notifications.AdminMessage](ctx),
		setting.RegisterForContext[*uiworkloads.EnableNIM](ctx),
		setting.RegisterForContext[*uiworkloads.DeletedWorkloadsView](ctx),
		setting.RegisterForContext[*uiworkloads.AllowGPT2Model](ctx),
		setting.RegisterForContext[*uiworkloads.EnableModelCatalog](ctx),
		setting.RegisterForContext[*uiappearance.BannerConfig](ctx),
		setting.RegisterForContext[*branding.Logo](ctx),
	)
}

func MigrateSettings(ctx context.Context, logoMigrator *branding.LogoMigrator) error {
	return errors.Join(
		setting.MigrateForContext[*notifications.AdminMessage](ctx),
		setting.MigrateForContext[*uiworkloads.EnableNIM](ctx),
		setting.MigrateForContext[*uiworkloads.DeletedWorkloadsView](ctx),
		setting.MigrateForContext[*uiworkloads.AllowGPT2Model](ctx),
		setting.MigrateForContext[*uiworkloads.EnableModelCatalog](ctx),
		logoMigrator.MigrateWithContext(ctx),
	)
}
