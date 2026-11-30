/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"
	"fmt"
	"os"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/agent/pkg/startup"
	anyworkload "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/anyworkload-controller/pkg/startup"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	"golang.org/x/sync/errgroup"
	ctrl "sigs.k8s.io/controller-runtime"
)

func runAgentCommand(ctx context.Context) error {
	secretFile := os.Getenv("RUNAI_AGENT_SECRET_FILE")
	if secretFile == "" {
		secretFile = constants.SecretMountPath
	}
	run, err := configureAgent(secretFile, "")
	if err != nil {
		return err
	}
	return run(ctx)
}

func configureAnyWorkload(certDir string) (func(context.Context) error, error) {
	kube, err := ctrl.GetConfig()
	if err != nil {
		return nil, fmt.Errorf("load anyworkload-controller Kubernetes config: %w", err)
	}
	var serving *anyworkload.ServingOptions
	if certDir != "" {
		serving = &anyworkload.ServingOptions{CertDir: certDir, MetricsPort: 9401, WebhookPort: 9444}
	}
	recovery, err := configureAdviceRestart()
	if err != nil {
		return nil, err
	}
	embedKarta := os.Getenv("RUNAI_EMBED_KARTA") == "true"
	return func(ctx context.Context) error {
		if !embedKarta {
			return anyworkload.Run(ctx, kube, serving, recovery...)
		}
		workers, ctx := errgroup.WithContext(ctx)
		workers.Go(func() error { return runKartaOperator(ctx, kube) })
		workers.Go(func() error { return anyworkload.Run(ctx, kube, serving, recovery...) })
		return workers.Wait()
	}, nil
}

func configureAgent(secretFile, endpoint string) (func(context.Context) error, error) {
	kube, err := ctrl.GetConfig()
	if err != nil {
		return nil, fmt.Errorf("load Agent Kubernetes config: %w", err)
	}
	if err := startup.Configure(secretFile, endpoint); err != nil {
		return nil, fmt.Errorf("configure Agent: %w", err)
	}
	var options startup.Options
	if endpoint != "" {
		options = startup.Options{ControllerMetricsAddress: "0", RetryAuthentication: true}
	}
	return func(ctx context.Context) error {
		return startup.Run(ctx, kube, options)
	}, nil
}
