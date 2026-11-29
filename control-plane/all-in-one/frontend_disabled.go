//go:build !runai_frontend

/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import "io/fs"

func frontendAssets() (fs.FS, error) {
	return nil, nil
}
