/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"
	"fmt"
	"time"

	clients "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/clients/cache"
	clusterconfig "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/database/migrations"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/router"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/startup"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	dbconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaipubsub"
	"github.com/go-chi/chi/v5"
)

type clusterService struct {
	runtime serviceRuntime
	router  chi.Router
	startup startup.Runtime
}

func openClusterDB(base dbconfig.Config) (*runaidb.Instance, error) {
	return openServiceDB(base, "cluster-service", clusterconfig.Schema, migrations.Up)
}

func newClusterService(ctx context.Context, runtime serviceRuntime) (clusterService, error) {
	settingCtx := runtime.context(ctx)
	if err := startup.RegisterSettings(settingCtx); err != nil {
		return clusterService{}, fmt.Errorf("register cluster settings: %w", err)
	}
	if err := startup.MigrateSettings(settingCtx); err != nil {
		return clusterService{}, fmt.Errorf("migrate cluster settings: %w", err)
	}
	clients.Init()
	service := startup.NewServices()
	handler := router.CreateRouter(service.Services)
	return clusterService{
		runtime: runtime, router: scopedRouter{Router: handler, runtime: runtime}, startup: service,
	}, nil
}

func (s clusterService) startHelpers(ctx context.Context) {
	s.startup.StartHelpers(s.runtime.context(ctx))
	go reportClusterPubsubStatus(ctx)
}

func reportClusterPubsubStatus(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for !runaipubsub.IsInitialized() {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
	cfg := *config.Get[*clusterconfig.Service]()
	cfg.PubsubInitialized = true
	if err := config.Set(&cfg); err != nil {
		logging.Warnf("set cluster service event bus status: %v", err)
	}
}
