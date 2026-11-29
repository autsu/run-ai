/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package router

import (
	"net/http"

	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/middleware"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/services"
	middlewares "github.com/dsx-ai-factory/run-ai/runai-application-packages/old-auth-token-middleware"
	logginghttp "github.com/dsx-ai-factory/run-ai/runai-common-packages/logging/http"
	runaimetrics "github.com/dsx-ai-factory/run-ai/runai-common-packages/metrics/http"
	runaictx "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaictx/http"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/setting"
	tracing "github.com/dsx-ai-factory/run-ai/runai-common-packages/tracing/http"
	"github.com/go-chi/chi/v5"
)

func CreateRouter() chi.Router {
	return CreateRouterWithDatabase(nil)
}

// CreateRouterWithDatabase builds the standard API using the supplied service database.
func CreateRouterWithDatabase(database *runaidb.Instance) chi.Router {
	return CreateRouterWithRuntime(database, nil)
}

// CreateRouterWithRuntime mounts the original routes with service-local dependencies.
func CreateRouterWithRuntime(database *runaidb.Instance, settings *setting.Instance) chi.Router {
	healthApiService := services.NewHealthApiService()
	healthApiController := api.NewHealthAPIController(healthApiService)

	router := api.NewRouter()

	settingsService := services.NewSettingsService()
	settingsController := api.NewSettingsAPIController(settingsService)

	workloadsV2Service := services.NewWorkloadsV2Service()
	workloadsV2Controller := api.NewWorkloadsV2APIController(workloadsV2Service)

	nimServicesService := services.NewNimServicesService()
	nimServicesController := api.NewNVIDIANIMAPIController(nimServicesService)

	router.Group(func(router chi.Router) {
		if database != nil || settings != nil {
			router.Use(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					ctx := r.Context()
					if database != nil {
						ctx = runaidb.WithInstance(ctx, database)
					}
					if settings != nil {
						ctx = setting.WithInstance(ctx, settings)
					}
					next.ServeHTTP(w, r.WithContext(ctx))
				})
			})
		}
		router.Use(tracing.HttpMiddleware)
		router.Use(runaictx.ContextMiddleware)
		router.Use(middleware.RequestContextMiddleware)
		router.Use(runaimetrics.HttpMiddleware)
		router.Use(logginghttp.HttpMiddleware)
		router.Use(middlewares.PreserveJwtToken)

		api.AddRoutes(router,
			healthApiController,
			settingsController,
			workloadsV2Controller,
			nimServicesController)
	})

	return router
}
