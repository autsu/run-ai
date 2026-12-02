/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package migrations

import "embed"

// Up provides the tracker schema migrations for the combined runtime.
//
//go:embed up/*.sql
var Up embed.FS
