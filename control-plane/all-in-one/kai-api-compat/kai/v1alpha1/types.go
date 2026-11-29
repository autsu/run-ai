/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package v1alpha1

import (
	api "github.com/kai-scheduler/api/kai/v1alpha1"
	"k8s.io/apimachinery/pkg/runtime"
)

func AddToScheme(scheme *runtime.Scheme) error {
	return api.AddToScheme(scheme)
}

var SchemeGroupVersion = api.SchemeGroupVersion

type Topology = api.Topology
type TopologyList = api.TopologyList
type TopologyLevel = api.TopologyLevel
type TopologySpec = api.TopologySpec
