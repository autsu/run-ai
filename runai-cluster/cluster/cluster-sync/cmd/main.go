/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"os"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/config"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/logger"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/cluster-sync/pkg/startup"
	"go.uber.org/zap"
	"k8s.io/client-go/tools/clientcmd"
	ctrl "sigs.k8s.io/controller-runtime"

	_ "github.com/dsx-ai-factory/run-ai/runai-common-packages/fips"
)

func main() {
	logger.InitLogger()
	config.Init()
	kube, err := ctrl.GetConfig()
	if path := os.Getenv("KUBE_CONFIG_FILE_PATH"); err != nil && path != "" {
		kube, err = clientcmd.BuildConfigFromFlags("", path)
	}
	if err != nil {
		zap.S().Fatalf("Load cluster sync Kubernetes configuration: %v", err)
	}
	if err := startup.Run(ctrl.SetupSignalHandler(), kube, false); err != nil {
		zap.S().Fatalf("Cluster sync stopped: %v", err)
	}
}
