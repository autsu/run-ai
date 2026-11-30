/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"
	"fmt"

	kartaoperator "github.com/dsx-ai-factory/workload-map/operator/pkg"
	karta "github.com/dsx-ai-factory/workload-map/pkg/api/runai/v1alpha1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
)

func runKartaOperator(ctx context.Context, kube *rest.Config) error {
	// Dromos still uses the original Karta SDK module for the same GVK.
	scheme := runtime.NewScheme()
	if err := karta.AddToScheme(scheme); err != nil {
		return fmt.Errorf("register Workload-Map APIs: %w", err)
	}
	if err := apiextensionsv1.AddToScheme(scheme); err != nil {
		return fmt.Errorf("register CRD APIs for Workload-Map: %w", err)
	}
	manager, err := ctrl.NewManager(kube, ctrl.Options{
		Scheme:  scheme,
		Logger:  zap.New().WithName("workload-map"),
		Metrics: metricsserver.Options{BindAddress: "0"},
		Cache: cache.Options{ByObject: map[client.Object]cache.ByObject{
			&apiextensionsv1.CustomResourceDefinition{}: {Transform: kartaoperator.TrimCRDFields},
		}},
	})
	if err != nil {
		return fmt.Errorf("create Workload-Map manager: %w", err)
	}
	reconciler := kartaoperator.NewReconciler(manager.GetClient(), manager.GetEventRecorder(kartaoperator.ControllerName))
	if err := reconciler.SetupWithManager(manager); err != nil {
		return fmt.Errorf("configure Workload-Map operator: %w", err)
	}
	if err := manager.Start(ctx); err != nil {
		return fmt.Errorf("run Workload-Map operator: %w", err)
	}
	return nil
}
