/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/agent/pkg/startup"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	"github.com/rs/zerolog/log"
	ctrl "sigs.k8s.io/controller-runtime"

	_ "github.com/dsx-ai-factory/run-ai/runai-common-packages/fips"
)

func main() {
	// Used by kubectl exec in the shell-less image.
	version := flag.Bool("version", false, "print cluster version and exit")
	flag.Parse()
	if *version {
		fmt.Printf("CLUSTER_VERSION=%s\n", os.Getenv("CLUSTER_VERSION"))
		return
	}
	if err := startup.Configure(constants.SecretMountPath, ""); err != nil {
		log.Fatal().Err(err).Msg("Unable to configure Agent")
	}
	if err := startup.Run(ctrl.SetupSignalHandler(), ctrl.GetConfigOrDie(), startup.Options{}); err != nil {
		log.Fatal().Err(err).Msg("Agent stopped")
	}
}
