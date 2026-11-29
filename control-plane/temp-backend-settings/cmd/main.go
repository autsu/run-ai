/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"os"

	authorization_client "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client"
	"github.com/dsx-ai-factory/run-ai/control-plane/temp-backend-settings/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/temp-backend-settings/pkg/startup"
	runai_config "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	_ "github.com/dsx-ai-factory/run-ai/runai-common-packages/fips"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/metrics"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	runaihttp "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaihttp"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/tracing"
)

func init() {
	logging.Init(nil)
	_, _ = metrics.Init(nil)
	_, _ = tracing.Init(nil)
	config.InitConfig()
	runaidb.SetLogger(logging.Actual())
	if err := runaidb.Init(nil); err != nil {
		logging.Fatalf("failed to initialize database: %v", err)
	}
	authorization_client.Init(nil)
}

func main() {
	logging.Infof("Starting temp-backend-settings")

	svcConfig := runai_config.Get[*config.ServicesConfig]()
	handler, _ := startup.CreateRouter(svcConfig, nil)
	runaihttp.ServeHTTP(handler, nil)
	logging.Infof("Shutting down temp-backend-settings")
	os.Exit(0)
}
