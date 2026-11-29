/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package setting

import (
	"context"
	"fmt"
	"reflect"
	"sync"

	errHandler "github.com/dsx-ai-factory/run-ai/runai-common-packages/setting/error"
	manager "github.com/dsx-ai-factory/run-ai/runai-common-packages/setting/manager"
)

type SettingsManager interface {
	Register(setting manager.Settinger) error
	Get(ctx context.Context, tenantId string, settingKey string) (manager.Settinger, error)
	GetAll(ctx context.Context, tenantId, category string) ([]manager.Settinger, error)
	Update(ctx context.Context, tenantId string, settingKey string, updateByCustomer bool, value interface{}) error
	ShouldMigrateSetting(key string) (bool, error)
	UpdateAllTenantsByKey(settingKey string, tenantIdToSettingValue []manager.TenantSettingValueForBackendResponse) error
}

type BackendClient interface {
	GetSettingByKeyForAllTenants(ctx context.Context, key string) (*manager.SettingValuesForAllTenantsBackendResponse, error)
}

var (
	once            sync.Once
	settingsManager SettingsManager
	backendClient   BackendClient
)

type SettingConfig struct {
	CacheEnabled           bool
	CacheExpirationMinutes *int
	BackendClient          BackendClient
}

func Init(settingConfig *SettingConfig, settingsDal manager.SettingsDal) {
	once.Do(func() {
		var cacheConfig *manager.CacheConfig
		if settingConfig != nil {
			cacheConfig = &manager.CacheConfig{
				Enabled:           settingConfig.CacheEnabled,
				ExpirationMinutes: settingConfig.CacheExpirationMinutes,
			}
			if settingConfig.BackendClient != nil {
				backendClient = settingConfig.BackendClient
			}
		}
		settingsManager = manager.NewManager(settingsDal, cacheConfig)
	})
}

func initializSetting[T manager.Settinger]() T {
	var c T
	cType := reflect.TypeOf(c)
	if cType.Kind() != reflect.Ptr {
		return c
	}
	elemType := cType.Elem()
	newValue := reflect.New(elemType).Interface().(T)
	return newValue
}

func Register[T manager.Settinger]() error {
	return RegisterForContext[T](context.Background())
}

func RegisterForContext[T manager.Settinger](ctx context.Context) error {
	settings, err := instanceForContext(ctx)
	if err != nil {
		return err
	}
	return settings.manager.Register(initializSetting[T]())
}

func Validate[T manager.Settinger](settingValue manager.Settinger) bool {
	setting := initializSetting[T]()
	return setting.Validate(settingValue)
}

func Get[T manager.Settinger](tenantId string) (T, error) {
	return GetForContext[T](context.Background(), tenantId)
}

func GetForContext[T manager.Settinger](ctx context.Context, tenantId string) (T, error) {
	var zeroValue T
	settings, err := instanceForContext(ctx)
	if err != nil {
		return zeroValue, err
	}
	setting := initializSetting[T]()
	settingKey := setting.Key()

	s, err := settings.manager.Get(ctx, tenantId, settingKey)
	if err != nil {
		return zeroValue, err
	}
	typedSetting, ok := s.(T)
	if !ok {
		return zeroValue, errHandler.ErrorInternal{
			Message: fmt.Sprintf("failed to get setting by key: '%s'. type error", settingKey),
		}
	}
	return typedSetting, nil
}

func GetAll(tenantId, category string) ([]manager.Settinger, error) {
	return GetAllForContext(context.Background(), tenantId, category)
}

func GetAllForContext(ctx context.Context, tenantId, category string) ([]manager.Settinger, error) {
	settings, err := instanceForContext(ctx)
	if err != nil {
		return nil, err
	}
	return settings.manager.GetAll(ctx, tenantId, category)
}

func Update[T manager.Settinger](tenantId string, value interface{}) *updateBuilder[T] {
	return &updateBuilder[T]{
		tenantId:     tenantId,
		value:        value,
		updateByUser: true,
	}
}

func Migrate[T manager.Settinger]() error {
	return MigrateForContext[T](context.Background())
}

func MigrateForContext[T manager.Settinger](ctx context.Context) error {
	settings, err := instanceForContext(ctx)
	if err != nil {
		return err
	}
	setting := initializSetting[T]()
	settingKey := setting.Key()

	shouldMigrate, err := settings.manager.ShouldMigrateSetting(settingKey)
	if err != nil {
		return errHandler.ErrorInternal{
			Message: fmt.Sprintf("failed to migrate setting by key '%s'. err: %v", settingKey, err),
		}
	}
	if !shouldMigrate {
		return nil
	}

	if settings.backend == nil {
		return errHandler.ErrorInternal{
			Message: fmt.Sprintf("failed to migrate setting by key: '%s'. backend client not configured", settingKey),
		}
	}

	tenantIdToSettingValue, err := settings.backend.GetSettingByKeyForAllTenants(ctx, settingKey)
	if err != nil {
		return errHandler.ErrorInternal{
			Message: fmt.Sprintf("failed to migrate setting by key: '%s'. err: %v", settingKey, err),
		}
	}

	if tenantIdToSettingValue == nil || len(tenantIdToSettingValue.Values) == 0 {
		return nil
	}

	return settings.manager.UpdateAllTenantsByKey(settingKey, tenantIdToSettingValue.Values)
}

func SetMock(mockManager SettingsManager) {
	settingsManager = mockManager
}

// Instance keeps each service's registered settings and storage independent.
type Instance struct {
	manager SettingsManager
	backend BackendClient
}

func NewInstance(dal manager.SettingsDal, backend BackendClient) *Instance {
	return &Instance{manager: manager.NewManager(dal, nil), backend: backend}
}

type instanceKey struct{}

func WithInstance(ctx context.Context, settings *Instance) context.Context {
	return context.WithValue(ctx, instanceKey{}, settings)
}

func instanceForContext(ctx context.Context) (Instance, error) {
	if instance, ok := ctx.Value(instanceKey{}).(*Instance); ok && instance != nil {
		return *instance, nil
	}
	if settingsManager == nil {
		return Instance{}, errHandler.ErrorInternal{Message: "setting package is not initialized"}
	}
	return Instance{manager: settingsManager, backend: backendClient}, nil
}
