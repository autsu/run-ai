/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"
	"flag"
	"time"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/go_migrations"
	helper_job "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/helper-job"
	pubsub "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/pubsub"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/router"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/startup"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/cache/v2"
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
	config.Init()
	runaidb.SetLogger(logging.Actual())
	if err := runaidb.Init(nil); err != nil {
		logging.Fatalf("Failed to initialize database: %v", err)
	}
	err := go_migrations.Migrate()
	if err != nil {
		logging.Fatalf("Failed to run go DB migrations: %v", err)
	}

	err = cache.Init(nil)
	if err != nil {
		logging.Errorf("Failed to initialize cache: %v", err)
	}
	startup.InitializeClients()
	if !helper_job.ShouldRunAsJob() {
		runaipubsub.SetLogger(logging.Actual())
		if _, err := runaipubsub.InitAsync(nil); err != nil {
			logging.Fatalf("Failed to initialize pubsub: %v", err)
		}
	}

	startup.InitializePresets(context.Background())

	setting.Init(&setting.SettingConfig{BackendClient: startup.SettingsBackend()}, nil)
	if err := startup.RegisterSettings(context.Background()); err != nil {
		logging.Errorf("Failed to register workload settings: %v", err)
	}
}

func main() {
	if helper_job.ShouldRunAsJob() {
		startHelperJob()
		return
	}

	if err := startup.MigrateSettings(context.Background()); err != nil {
		logging.Fatalf("failed to migrate settings: %v", err)
	}
	logging.Infof("settings migration completed successfully")

	var wait time.Duration
	flag.DurationVar(&wait, "graceful-timeout", time.Second*15, "the duration for which the server gracefully wait for existing connections to finish - e.g. 15s or 1m")
	flag.Parse()

	pubsub.Register()
	defer runaipubsub.Close()

	runaihttp.ServeHTTP(router.CreateRouter(), nil)

	logging.Infof("shutting down")
}

func startHelperJob() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	startup.StartHelpers(ctx)

	var wait time.Duration
	flag.DurationVar(&wait, "graceful-timeout", time.Second*15, "the duration for which the server gracefully wait for existing connections to finish - e.g. 15s or 1m")
	flag.Parse()
	runaihttp.ServeHTTP(router.CreateHelperRouter(), nil)
	logging.Infof("shutting down")
}
