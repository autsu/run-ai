/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"

	"github.com/dsx-ai-factory/run-ai/control-plane/temp-backend-settings/pkg/services"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/setting/manager"
)

type legacySettingsBackend struct {
	service *services.InternalAPIService
}

func (b legacySettingsBackend) GetSettingByKeyForAllTenants(ctx context.Context, key string) (*manager.SettingValuesForAllTenantsBackendResponse, error) {
	settings, err := b.service.GetTenantSettingsByKey(ctx, key)
	if err != nil {
		return nil, err
	}
	values := make([]manager.TenantSettingValueForBackendResponse, 0, len(settings.Values))
	for _, setting := range settings.Values {
		values = append(values, manager.TenantSettingValueForBackendResponse{
			TenantId: setting.TenantID,
			Value:    setting.Value,
		})
	}
	return &manager.SettingValuesForAllTenantsBackendResponse{Key: settings.Key, Values: values}, nil
}
