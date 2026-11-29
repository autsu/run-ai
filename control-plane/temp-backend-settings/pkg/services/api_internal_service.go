/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package services

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/dsx-ai-factory/run-ai/control-plane/temp-backend-settings/internal/generated/pkg/api"
	"github.com/dsx-ai-factory/run-ai/control-plane/temp-backend-settings/pkg/dao"
	"github.com/dsx-ai-factory/run-ai/control-plane/temp-backend-settings/pkg/types"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
)

type TenantSettingValue struct {
	TenantID int         `json:"tenantId"`
	Value    interface{} `json:"value"`
}

type TenantSettingsByKey struct {
	Key    string               `json:"key"`
	Values []TenantSettingValue `json:"values"`
}

var errUnknownSetting = errors.New("unknown setting key")

type InternalAPIService struct {
	settingsDao *dao.TenantSettingsDAO
}

func NewInternalAPIService(settingsDao *dao.TenantSettingsDAO) *InternalAPIService {
	return &InternalAPIService{
		settingsDao: settingsDao,
	}
}

func (s *InternalAPIService) GetSettingByKeyForAllTenants(ctx context.Context, key string) (api.ImplResponse, error) {
	result, err := s.GetTenantSettingsByKey(ctx, key)
	if errors.Is(err, errUnknownSetting) {
		return api.Response(http.StatusBadRequest, api.Error{
			Code:    http.StatusBadRequest,
			Message: err.Error(),
		}), nil
	}
	if err != nil {
		logging.Errorf("failed to get setting by key for all tenants: %v", err)
		return api.Response(http.StatusInternalServerError, api.Error{
			Code:    http.StatusInternalServerError,
			Message: "failed to get setting for all tenants",
		}), nil
	}
	return api.Response(http.StatusOK, result), nil
}

// GetTenantSettingsByKey returns the same values as the internal HTTP endpoint.
func (s *InternalAPIService) GetTenantSettingsByKey(ctx context.Context, key string) (TenantSettingsByKey, error) {
	dbKey, originalKey, ok := types.LookupTenantSettingKey(key)
	if !ok {
		return TenantSettingsByKey{}, fmt.Errorf("%w: %s", errUnknownSetting, key)
	}

	result, err := s.settingsDao.GetByKeyForAllTenants(ctx, dbKey)
	if err != nil {
		return TenantSettingsByKey{}, err
	}

	values := make([]TenantSettingValue, 0, len(result))
	for tenantID, value := range result {
		values = append(values, TenantSettingValue{TenantID: tenantID, Value: value})
	}

	return TenantSettingsByKey{Key: originalKey, Values: values}, nil
}
