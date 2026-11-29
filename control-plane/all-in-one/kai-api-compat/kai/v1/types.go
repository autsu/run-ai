/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package v1

import (
	api "github.com/kai-scheduler/api/kai/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

func AddToScheme(scheme *runtime.Scheme) error {
	return api.AddToScheme(scheme)
}

type ActionConfig = api.ActionConfig
type MinRuntime = api.MinRuntime
type PlacementStrategy = api.PlacementStrategy
type PluginConfig = api.PluginConfig
