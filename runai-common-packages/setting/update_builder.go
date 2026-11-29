/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package setting

import (
	"context"

	manager "github.com/dsx-ai-factory/run-ai/runai-common-packages/setting/manager"
)

type updateBuilder[T manager.Settinger] struct {
	tenantId     string
	value        interface{}
	updateByUser bool
}

func (ub *updateBuilder[T]) UpdatedByUser() *updateBuilder[T] {
	ub.updateByUser = true
	return ub
}

func (ub *updateBuilder[T]) UpdatedBySystem() *updateBuilder[T] {
	ub.updateByUser = false
	return ub
}

func (ub *updateBuilder[T]) Execute() error {
	return ub.ExecuteForContext(context.Background())
}

func (ub *updateBuilder[T]) ExecuteForContext(ctx context.Context) error {
	settings, err := instanceForContext(ctx)
	if err != nil {
		return err
	}
	setting := initializSetting[T]()
	settingKey := setting.Key()
	return settings.manager.Update(ctx, ub.tenantId, settingKey, ub.updateByUser, ub.value)
}
