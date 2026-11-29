/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"
	"errors"

	manager "github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/services"
	workloads "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/common"
	workloadcrud "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/services_crud"
	events "github.com/dsx-ai-factory/run-ai/runai-application-packages/async-events"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaipubsub"
)

func registerEvents(workloadService, managerService serviceRuntime) {
	subscribe(workloadService, workloadcrud.AssetModified)
	subscribe(workloadService, workloadcrud.AssetDeleted)
	subscribe(workloadService, workloads.HandleProjectDeleteRequest)
	subscribe(managerService, manager.HandleProjectDeletedEvent)

	// Both standalone services subscribe to these events with separate consumers.
	// The combined process has one consumer and applies each event to both schemas.
	runaipubsub.SubscribeAsync(func(ctx context.Context, event *events.TenantDelete) error {
		return errors.Join(
			workloads.HandleTenantDeleteRequest(workloadService.context(ctx), event),
			manager.HandleTenantDeleteEvent(managerService.context(ctx), event),
		)
	})
	runaipubsub.SubscribeAsync(func(ctx context.Context, event *events.ClusterDelete) error {
		return errors.Join(
			workloads.HandleClusterDeleteRequest(workloadService.context(ctx), event),
			manager.HandleClusterDeleteEvent(managerService.context(ctx), event),
		)
	})
}

func subscribe[T any](runtime serviceRuntime, handle func(context.Context, *T) error) {
	runaipubsub.SubscribeAsync(func(ctx context.Context, event *T) error {
		return handle(runtime.context(ctx), event)
	})
}
