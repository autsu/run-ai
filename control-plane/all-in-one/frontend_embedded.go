//go:build runai_frontend

/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"embed"
	"io/fs"
)

//go:embed all:frontend-dist
var embeddedFrontend embed.FS

func frontendAssets() (fs.FS, error) {
	return fs.Sub(embeddedFrontend, "frontend-dist")
}
