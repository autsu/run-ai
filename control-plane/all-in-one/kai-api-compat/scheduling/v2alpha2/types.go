/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package v2alpha2

import (
	api "github.com/kai-scheduler/api/scheduling/v2alpha2"
	"k8s.io/apimachinery/pkg/runtime"
)

func AddToScheme(scheme *runtime.Scheme) error {
	return api.AddToScheme(scheme)
}

var (
	GroupVersion       = api.GroupVersion
	SchemeGroupVersion = api.GroupVersion
)

const (
	UnschedulableOnNodePool = api.UnschedulableOnNodePool
	NonPreemptibleOverQuota = api.NonPreemptibleOverQuota
	OverLimit               = api.OverLimit
)

type PodGroup = api.PodGroup
type PodGroupSpec = api.PodGroupSpec
type PodGroupStatus = api.PodGroupStatus
type UnschedulableExplanation = api.UnschedulableExplanation
