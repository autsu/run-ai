/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"
	"fmt"
	"os"
	"strconv"

	heimdall "github.com/dsx-ai-factory/nvidia-recovery/advice-operator/api/v1alpha1"
	adviceconfig "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/advice-restart-controller/pkg/config"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/advice-restart-controller/pkg/controller"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/dromos/pkg/app"
	globalconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	ctrl "sigs.k8s.io/controller-runtime"
)

func configureAdviceRestart() ([]app.Option, error) {
	mode := os.Getenv("RUNAI_ADVICE_MODE")
	switch mode {
	case "":
		return nil, nil
	case controller.ModeLog, controller.ModeAction:
	default:
		return nil, fmt.Errorf("RUNAI_ADVICE_MODE must be %q or %q", controller.ModeLog, controller.ModeAction)
	}
	if value, set := os.LookupEnv("RESTART_ENABLED"); set && value != "" {
		enabled, err := strconv.ParseBool(value)
		if err != nil || !enabled {
			return nil, fmt.Errorf("RUNAI_ADVICE_MODE requires RESTART_ENABLED=true")
		}
	}
	if err := globalconfig.Register[*adviceconfig.AdviceRestartControllerConfig](); err != nil {
		return nil, fmt.Errorf("register advice restart config: %w", err)
	}
	cfg := adviceconfig.Config()
	return []app.Option{
		app.WithSchemeBuilders(heimdall.AddToScheme),
		app.WithManagerSetup(func(_ context.Context, mgr ctrl.Manager) error {
			if _, err := mgr.GetRESTMapper().RESTMapping(heimdall.GroupVersion.WithKind("Advice").GroupKind(), heimdall.GroupVersion.Version); err != nil {
				return fmt.Errorf("resolve Heimdall Advice CRD: %w", err)
			}
			if err := controller.NewAdviceController(
				mgr.GetClient(), mgr.GetEventRecorderFor("advice-restart-controller"),
				mode, cfg.RestartLimit, cfg.MaxRetriesPerAdvice,
			).SetupWithManager(mgr); err != nil {
				return fmt.Errorf("register advice restart controller: %w", err)
			}
			return nil
		}),
	}, nil
}
