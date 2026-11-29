/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

/*
 * BFF Service - Backend for Frontend Service
 * API version: 1.0.0
 * Contact: support@run.ai
 */

package main

import (
	"context"
	"os"
	"time"

	authorization_client "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client"
	"github.com/dsx-ai-factory/run-ai/control-plane/bff-service/internal/auth"
	"github.com/dsx-ai-factory/run-ai/control-plane/bff-service/internal/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/bff-service/pkg/clients"
	"github.com/dsx-ai-factory/run-ai/control-plane/bff-service/pkg/settings/branding"
	"github.com/dsx-ai-factory/run-ai/control-plane/bff-service/pkg/startup"
	system_notification "github.com/dsx-ai-factory/run-ai/control-plane/bff-service/pkg/system-notification"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/cache/v2"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/cache/v2/options"
	runai_config "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/metrics"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaihttp"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/setting"

	_ "github.com/dsx-ai-factory/run-ai/runai-common-packages/fips"
)

var logoMigrator *branding.LogoMigrator

func init() {
	logging.Init(nil)
	metrics.Init(nil)
	config.InitConfig()
	runaidb.SetLogger(logging.Actual())
	if err := runaidb.Init(nil); err != nil {
		logging.Fatalf("failed to initialize database: %v", err)
	}
	initCache()

	authorization_client.Init(nil)
	if runai_config.Get[*config.Configuration]().UseMocks {
		clients.SetMockBackendClient(&clients.MockBackendClient{})
		clients.SetMockTenantsManagerClient(&clients.MockTenantsManagerClient{})
		authorization_client.SetMockAuthorizationClient(auth.MockService{})
	}
	backendConfig := runai_config.Get[*config.Backend]()
	backendClient := clients.NewBackendClient(backendConfig.BackendUrl)
	tmClient := clients.NewTenantsManagerClient(backendConfig.TenantManagerUrl)
	logoMigrator = branding.NewLogoMigrator(tmClient)

	setting.Init(&setting.SettingConfig{
		BackendClient: backendClient,
	}, nil)

	if err := startup.RegisterSettings(context.Background()); err != nil {
		logging.Fatalf("failed to register settings: %v", err)
	}
}

func main() {
	runSettingsMigration()
	serveHTTP()
}

func serveHTTP() {
	serviceConfig := runai_config.Get[*config.Service]()
	logging.Infof("serving HTTP for Run:ai version %s", serviceConfig.RunaiVersion)
	runaihttp.ServeHTTP(
		startup.NewRouter(),
		nil,
	)
	os.Exit(0)
}

func runSettingsMigration() {
	logging.Infof("running settings migration...")
	if err := startup.MigrateSettings(context.Background(), logoMigrator); err != nil {
		logging.Fatalf("failed to migrate settings: %v", err)
	}
	logging.Infof("settings migration completed successfully")
}

func initCache() {
	cache.SetLogger(logging.Actual())
	if _, err := cache.InitAsync(nil); err != nil {
		logging.Errorf("failed to initialize cache: %v", err)
		return
	}

	cache.RegisterStoreAsync[system_notification.Message](options.Ttl(24 * 7 * time.Hour))
}
