/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/startup"
	"github.com/rs/zerolog/log"
	ctrl "sigs.k8s.io/controller-runtime"

	_ "github.com/dsx-ai-factory/run-ai/runai-common-packages/fips"
)

func main() {
	if err := startup.Run(ctrl.SetupSignalHandler(), ctrl.GetConfigOrDie(), startup.Options{}); err != nil {
		log.Fatal().Err(err).Msg("external workload integrator stopped")
	}
}
