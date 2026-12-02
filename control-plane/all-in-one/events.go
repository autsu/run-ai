/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"
	"errors"

	authpubsub "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/pubsub"
	clusterasync "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/services/async"
	tracker "github.com/dsx-ai-factory/run-ai/control-plane/k8s-objects-tracker/pkg/services"
	orgpubsub "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/pubsub"
	orgservices "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/services"
	policies "github.com/dsx-ai-factory/run-ai/control-plane/policy-service/pkg/services"
	manager "github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/services"
	workloads "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/common"
	workloadcrud "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/services_crud"
	events "github.com/dsx-ai-factory/run-ai/runai-application-packages/async-events"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaipubsub"
)

func registerEvents(workloadService, managerService serviceRuntime, org organizationService, cluster clusterService, auth authorizationService, policy serviceRuntime, identity identityService, objectsTracker serviceRuntime) {
	subscribe(auth.runtime, authpubsub.ClusterPendingDeleteHandler())
	runaipubsub.SubscribeAsync(func(ctx context.Context, event *events.AssetModified) error {
		return errors.Join(
			workloadcrud.AssetModified(workloadService.context(ctx), event),
			policies.AssetModified(policy.context(ctx), event),
		)
	})
	runaipubsub.SubscribeAsync(func(ctx context.Context, event *events.AssetDeleted) error {
		return errors.Join(
			workloadcrud.AssetDeleted(workloadService.context(ctx), event),
			policies.AssetDeleted(policy.context(ctx), event),
		)
	})
	runaipubsub.SubscribeAsync(func(ctx context.Context, event *events.ProjectDeleteRequest) error {
		return errors.Join(
			workloads.HandleProjectDeleteRequest(workloadService.context(ctx), event),
			policies.HandleProjectDeleteRequest(policy.context(ctx), event),
		)
	})

	// The combined process dispatches each event with every subscriber's context.
	deleteTenant := orgpubsub.TenantDeletionHandler(orgservices.NewHardTenantDeletionService())
	deleteCluster := orgpubsub.ClusterDeletionHandler(org.notifications)
	clusterDelete := clusterasync.NewClusterDeleteSubscriber(cluster.startup.Services.ClusterDeleter)
	clusterTenantDelete := clusterasync.NewTenantDeleteSubscriber(cluster.startup.Services.ClusterDeleter)
	deleteAccessRulesForCluster := authpubsub.ClusterDeleteRequestHandler(auth.internal)
	deleteAccessRulesForProject := authpubsub.ProjectDeletionHandler(auth.internal)
	deleteAccessRulesForTenant := authpubsub.TenantDeletionHandler()
	runaipubsub.SubscribeAsync(func(ctx context.Context, event *events.ProjectDeleted) error {
		return errors.Join(
			manager.HandleProjectDeletedEvent(managerService.context(ctx), event),
			deleteAccessRulesForProject(auth.runtime.context(ctx), event),
			tracker.HandleProjectDeletedEvent(objectsTracker.context(ctx), event),
		)
	})
	runaipubsub.SubscribeAsync(func(ctx context.Context, event *events.TenantDelete) error {
		return errors.Join(
			workloads.HandleTenantDeleteRequest(workloadService.context(ctx), event),
			manager.HandleTenantDeleteEvent(managerService.context(ctx), event),
			deleteTenant(org.runtime.context(ctx), event),
			clusterTenantDelete.TenantDeleteSubscribeHandler(cluster.runtime.context(ctx), event),
			deleteAccessRulesForTenant(auth.runtime.context(ctx), event),
			policies.HandleTenantDeleteRequest(policy.context(ctx), event),
			tracker.HandleTenantDeleteEvent(objectsTracker.context(ctx), event),
		)
	})
	runaipubsub.SubscribeAsync(func(ctx context.Context, event *events.ClusterDelete) error {
		return errors.Join(
			workloads.HandleClusterDeleteRequest(workloadService.context(ctx), event),
			manager.HandleClusterDeleteEvent(managerService.context(ctx), event),
			deleteCluster(org.runtime.context(ctx), event),
			clusterDelete.ClusterDeleteSubscribeHandler(cluster.runtime.context(ctx), event),
			deleteAccessRulesForCluster(auth.runtime.context(ctx), event),
			policies.HandleClusterDeleteRequest(policy.context(ctx), event),
			identity.handleClusterDelete(ctx, event),
			tracker.HandleClusterDeleteEvent(objectsTracker.context(ctx), event),
		)
	})
}

func subscribe[T any](runtime serviceRuntime, handle func(context.Context, *T) error) {
	runaipubsub.SubscribeAsync(func(ctx context.Context, event *T) error {
		return handle(runtime.context(ctx), event)
	})
}
