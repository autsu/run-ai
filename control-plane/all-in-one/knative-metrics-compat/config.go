/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

// Package metrics preserves the configuration name used by Tekton's API types.
package metrics

import "knative.dev/pkg/observability/configmap"

func ConfigMapName() string {
	return configmap.Name()
}
