/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

// Run:ai's anyworkload-controller binary: a thin consumer of the dromos library
// that wires the Run:AI / KAI conventions the dromos plugins do not own.
package main

import (
	"os"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/anyworkload-controller/pkg/startup"
	"github.com/rs/zerolog/log"
	ctrl "sigs.k8s.io/controller-runtime"

	_ "github.com/dsx-ai-factory/run-ai/runai-common-packages/fips"
)

func main() {
	if err := startup.Run(ctrl.SetupSignalHandler(), nil, nil); err != nil {
		log.Error().Err(err).Msg("anyworkload-controller exited with error")
		os.Exit(1)
	}
}
