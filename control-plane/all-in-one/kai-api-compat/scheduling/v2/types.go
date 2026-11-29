/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

// Package v2 exposes the KAI API type imported by the Run:ai SDK at its old path.
package v2

import (
	api "github.com/kai-scheduler/api/scheduling/v2"
	"k8s.io/apimachinery/pkg/runtime"
)

func AddToScheme(scheme *runtime.Scheme) error {
	return api.AddToScheme(scheme)
}

type QueueStatus = api.QueueStatus
type Queue = api.Queue
