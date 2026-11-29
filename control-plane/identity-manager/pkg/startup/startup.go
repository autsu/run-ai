/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package startup

import (
	"context"
	"errors"
	"fmt"
	"time"

	internalcache "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/internal/cache"
	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/internal/iam"
	iamauth "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/internal/iam/auth"
	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/internal/notification"
	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/business"
	authmanager "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/business/authorization"
	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/database/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/realm/identity_provider"
	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/reconciler"
	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/reconciler/factory"
	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/router"
	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/services"
	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/settings"
	"github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/utils"
	globalconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/setting"
	"github.com/go-chi/chi/v5"
)

type Runtime struct {
	Router          chi.Router
	ServiceAccounts *services.ServiceAccountsApiService
}

func RegisterSettings(ctx context.Context) error {
	return errors.Join(
		setting.RegisterForContext[*settings.LogoutRedirectUri](ctx),
		setting.RegisterForContext[*settings.AutoRedirectSSO](ctx),
		setting.RegisterForContext[*settings.BrowserSessionTimeout](ctx),
	)
}

func Initialize(ctx context.Context) (Runtime, error) {
	iamArgs := globalconfig.Get[*config.Iam]()
	realmArgs := globalconfig.Get[*config.TenantRealm]()
	notifyArgs := globalconfig.Get[*config.Notify]()
	if globalconfig.Get[*config.Configuration]().AllowHTTPIdpUrls {
		utils.SetAllowHTTPScheme(true)
	}
	iamServices := iam.NewIamServices(iamArgs.Url, iamArgs.AdminUsername, iamArgs.AdminPassword)
	authCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := iamServices.SetLoginType(authCtx, iamauth.LoginTypeServiceAccount); err != nil {
		logging.Warnf("initialize identity service account: %v", err)
	}
	if err := iamServices.AuthService.ValidateServiceAccess(authCtx); err != nil {
		return Runtime{}, fmt.Errorf("validate Keycloak access: %w", err)
	}
	realmDAL := dao.NewRealmDao()
	reconciler := factory.BuildMasterReconciler(ctx, *iamServices, realmDAL, dao.NewReconcilerVersionsDao(), iamArgs)
	notification.Init(ctx)
	return NewRuntime(*iamServices, realmArgs, iamArgs, notifyArgs, reconciler, realmDAL, dao.NewIdpDao()), nil
}

func NewRuntime(
	iamServices iam.IamServiceContainer,
	realmArgs *config.TenantRealm,
	iamArgs *config.Iam,
	notifyArgs *config.Notify,
	reconciler reconciler.MasterReconcilerI,
	realmDAL business.RealmDal,
	idpDAL business.IdpDal,
) Runtime {
	internalcache.InitCacheStores(realmArgs.ClientCachingExpiration)
	auth := authmanager.NewAuthManager(realmDAL)
	accounts := services.NewServiceAccountsApiService(&iamServices, auth, realmDAL)
	handler := router.CreateRouter(
		iamServices, realmArgs, iamArgs, notifyArgs, reconciler,
		identity_provider.NewIdpRepresentationFactory(), realmDAL, idpDAL, realmArgs.AppHost, auth,
	)
	return Runtime{Router: handler, ServiceAccounts: accounts}
}
