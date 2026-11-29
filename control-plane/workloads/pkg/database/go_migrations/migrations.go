/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package go_migrations

import (
	"context"

	ri_migrations "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/go_migrations/ri"
)

func Migrate() error {
	return MigrateWithContext(context.Background())
}

func MigrateWithContext(ctx context.Context) error {
	return ri_migrations.InitInternalKartas(ctx)
}
