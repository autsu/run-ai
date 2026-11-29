/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"
	"time"

	tenantconfig "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/database/migrations"
	"github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/startup"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	dbconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaipubsub"
	"github.com/go-chi/chi/v5"
)

type tenantService struct {
	runtime serviceRuntime
	startup startup.Runtime
	router  chi.Router
}

func openTenantDB(base dbconfig.Config) (*runaidb.Instance, error) {
	return openServiceDB(base, "tenants-manager", "tenants_manager", migrations.Up)
}

func newTenantService(runtime serviceRuntime) tenantService {
	service := startup.NewServices()
	service.Subscriber.RegisterAsync(runtime.context)
	return tenantService{
		runtime: runtime, startup: service,
		router: scopedRouter{Router: service.Router, runtime: runtime},
	}
}

func (s tenantService) startHelpers(ctx context.Context) {
	settings := config.Get[*tenantconfig.Tenant]()
	if settings.Name == "" && settings.MngName == "" {
		return
	}
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for !runaipubsub.IsInitialized() {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
		s.startup.Bootstrap(s.runtime.context(ctx))
	}()
}
