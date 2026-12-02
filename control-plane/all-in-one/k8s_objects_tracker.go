/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	trackerAuth "github.com/dsx-ai-factory/run-ai/control-plane/k8s-objects-tracker/pkg/clients/authorization"
	trackerConfig "github.com/dsx-ai-factory/run-ai/control-plane/k8s-objects-tracker/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/k8s-objects-tracker/pkg/database/migrations"
	"github.com/dsx-ai-factory/run-ai/control-plane/k8s-objects-tracker/pkg/services"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	dbconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/config"
	"github.com/go-chi/chi/v5"
)

func openK8sObjectsTrackerDB(base dbconfig.Config) (*runaidb.Instance, error) {
	return openServiceDB(base, "k8s-objects-tracker", "k8s_objects_tracker", migrations.Up)
}

func connectK8sObjectsTrackerClients(address string) error {
	trackerConfig.Init()
	local := *config.Get[*trackerConfig.ServicesConfig]()
	local.AuthorizationUrl = address
	local.ClusterServiceUrl = address
	local.OrgUnitUrl = address
	if err := config.Set(&local); err != nil {
		return err
	}
	trackerAuth.InitClient()
	return nil
}

func newK8sObjectsTracker(runtime serviceRuntime) chi.Router {
	return scopedRouter{Router: services.CreateRouter(), runtime: runtime}
}
