/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/bff-service/pkg/database/migrations"
	"github.com/dsx-ai-factory/run-ai/control-plane/bff-service/pkg/settings/branding"
	"github.com/dsx-ai-factory/run-ai/control-plane/bff-service/pkg/startup"
	systemnotification "github.com/dsx-ai-factory/run-ai/control-plane/bff-service/pkg/system-notification"
	tenantapi "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/client/generated"
	tenantconfig "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/database/postgresdao"
	"github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/utils"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/cache/v2"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/cache/v2/options"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	dbconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/config"
	settingdb "github.com/dsx-ai-factory/run-ai/runai-common-packages/setting/database"
	"github.com/go-chi/chi/v5"
)

func openBffDB(base dbconfig.Config) (*runaidb.Instance, error) {
	return openServiceDB(base, "bff-service", "bff_service", migrations.Up)
}

func connectBffClient(address string) error {
	startup.InitConfig()
	bff := *config.Get[*tenantconfig.BffService]()
	bff.ServiceUrl = address
	return config.Set(&bff)
}

func newBffService(ctx context.Context, runtime, tenantRuntime serviceRuntime) (chi.Router, error) {
	ctx = runtime.context(ctx)
	if err := cache.RegisterStore[systemnotification.Message](options.Ttl(7 * 24 * time.Hour)); err != nil {
		return nil, fmt.Errorf("register system notification cache: %w", err)
	}
	if err := startup.RegisterSettings(ctx); err != nil {
		return nil, fmt.Errorf("register browser settings: %w", err)
	}
	dal := settingdb.NewSettingDALForDB(runaidb.DBForContext(ctx))
	migrator := branding.NewLogoMigratorWithDAL(legacyLogos{runtime: tenantRuntime}, dal)
	if err := startup.MigrateSettings(ctx, migrator); err != nil {
		return nil, fmt.Errorf("migrate browser settings: %w", err)
	}
	return scopedRouter{Router: startup.NewRouter(), runtime: runtime}, nil
}

type legacyLogos struct {
	runtime serviceRuntime
}

func (s legacyLogos) GetAllLogos(ctx context.Context, offset, limit int32) (*tenantapi.TenantLogosResponse, *http.Response, error) {
	logos, err := (&postgresdao.Logo{}).GetAll(s.runtime.context(ctx), int(offset), int(limit))
	if err != nil {
		return nil, nil, err.Err
	}
	response := &tenantapi.TenantLogosResponse{Logos: make([]tenantapi.TenantLogo, 0, len(*logos))}
	for _, logo := range *logos {
		item := tenantapi.TenantLogo{TenantId: int64(logo.TenantId)}
		if logo.LogoPng != nil {
			item.Logo = utils.ReconstructDataUrl(*logo.LogoPng)
		}
		response.Logos = append(response.Logos, item)
	}
	return response, nil, nil
}
