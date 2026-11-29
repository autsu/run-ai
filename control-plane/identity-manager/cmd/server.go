/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"

	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/internal/iam"
	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/business"
	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/pubsub"
	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/reconciler"
	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/startup"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaihttp"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaipubsub"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/setting"
)

func runServer(
	iamServices *iam.IamServiceContainer,
	masterReconciler reconciler.MasterReconcilerI,
	realmDal business.RealmDal,
	idpDal business.IdpDal,
	tenantRealmArgs *config.TenantRealm,
	iamArgs *config.Iam,
	notifyArgs *config.Notify,
) {
	runaipubsub.SetLogger(logging.Actual())
	if _, err := runaipubsub.InitAsync(nil); err != nil {
		logging.Fatalf("Failed to initialize pubsub: %v", err)
	}

	setting.Init(nil, nil)
	if err := startup.RegisterSettings(context.Background()); err != nil {
		logging.Errorf("Failed to register identity settings: %v", err)
	}

	runtime := startup.NewRuntime(*iamServices, tenantRealmArgs, iamArgs, notifyArgs, masterReconciler, realmDal, idpDal)
	pubsub.Register(runtime.ServiceAccounts)
	runaihttp.ServeHTTP(runtime.Router, nil)
}
