/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"
	"fmt"

	clusterconfig "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/config"
	clustersync "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/startup"
	externalworkloads "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/startup"
	"golang.org/x/sync/errgroup"
	ctrl "sigs.k8s.io/controller-runtime"
)

func configureStatusSync(endpoint string) (func(context.Context) error, error) {
	kube, err := ctrl.GetConfig()
	if err != nil {
		return nil, fmt.Errorf("load status synchronizer Kubernetes config: %w", err)
	}
	// Agent configuration has already loaded the cluster credentials.
	if err := clusterconfig.Configure("", endpoint, "9402"); err != nil {
		return nil, fmt.Errorf("configure status synchronizer: %w", err)
	}
	return func(ctx context.Context) error {
		workers, ctx := errgroup.WithContext(ctx)
		workers.Go(func() error { return externalworkloads.Run(ctx, kube, externalworkloads.Options{Embedded: true}) })
		workers.Go(func() error { return clustersync.Run(ctx, kube, true) })
		return workers.Wait()
	}, nil
}
