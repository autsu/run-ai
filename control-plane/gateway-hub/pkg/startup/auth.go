/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package startup

import (
	"net/http"

	"github.com/dsx-ai-factory/run-ai/control-plane/gateway-hub/internal/auth"
)

func Authentication(keycloakURL, managementRealm string) func(http.Handler) http.Handler {
	return auth.NewHandler(keycloakURL, managementRealm).Middleware
}
