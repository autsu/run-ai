/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/auth"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/internal/mocks"
	clients "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/clients/backend"
	clients_cache "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/clients/cache"

	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/pubsub"

	audit "github.com/dsx-ai-factory/run-ai/control-plane/audit-service/pkg/client"
	authorization_client "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/router"
	"github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/startup"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/cache/v2"
	runai_config "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/metrics"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaihttp"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaipubsub"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/setting"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/tracing"

	_ "github.com/dsx-ai-factory/run-ai/runai-common-packages/fips"
)

func init() {
	logging.Init(nil)
	metrics.Init(nil)
	tracing.Init(nil)
	audit.Init(nil)

	// Initialize config system
	config.Init("")
	// Initialize database with config
	runaidb.SetLogger(logging.Actual())
	if err := runaidb.Init(nil); err != nil {
		logging.Fatalf("Failed to initialize database: %v", err)
	}
	authorization_client.Init(nil)
	if runai_config.Get[*config.Service]().UseMocks {
		authorization_client.SetMockAuthorizationClient(auth.MockService{})
	}
	err := cache.Init(nil)
	if err != nil {
		logging.Errorf("Failed to initialize cache: %v", err)
	}
	clients_cache.Init()

	backendConfig := runai_config.Get[*config.Backend]()
	var backendClient setting.BackendClient = clients.NewBackendClient(backendConfig.TempBackendSettingsUrl)
	if runai_config.Get[*config.Service]().UseMocks {
		backendClient = mocks.BackendClient{}
	}
	setting.Init(&setting.SettingConfig{
		BackendClient: backendClient,
	}, nil)
	if err := startup.RegisterSettings(context.Background()); err != nil {
		logging.Errorf("Failed to register cluster settings: %v", err)
	}

	err = pubsub.Init()
	if err != nil {
		logging.Fatalf("Failed to initialize pubsub: %v", err)
	} else {
		go func() {
			start := time.Now()
			for runaipubsub.GetPubSuber() == nil {
				time.Sleep(10 * time.Second)
				logging.Debugf("Waiting for pubsub to be initialized")
			}
			logging.Infof("Pubsub successfully initialized after %f seconds", time.Since(start).Seconds())
			serviceConfig := runai_config.Get[*config.Service]()
			serviceConfig.PubsubInitialized = true
			if err := runai_config.Set(serviceConfig); err != nil {
				logging.Errorf("Failed to update service config: %v", err)
			}
		}()
	}
}

func main() {
	logging.Infof("Starting cluster service.")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	defer runaipubsub.Close()

	runSettingsMigration()

	runtime := startup.NewServices()
	pubsub.Register(runtime.Services.ClusterDeleter)
	runtime.StartHelpers(ctx)
	runaihttp.ServeHTTP(
		router.CreateRouter(runtime.Services),
		nil,
	)
}

func runSettingsMigration() {
	logging.Infof("running settings migration...")
	if err := startup.MigrateSettings(context.Background()); err != nil {
		logging.Fatalf("failed to migrate settings: %v", err)
	}

	logging.Infof("settings migration completed successfully")
}
