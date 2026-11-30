//go:build linux && cgo && !android

/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/dsx-ai-factory/health-validation/catalog"
	"github.com/dsx-ai-factory/health-validation/catalog/health"
	"github.com/dsx-ai-factory/health-validation/collect/observation"
	"github.com/dsx-ai-factory/health-validation/toolkit/app"
	"github.com/dsx-ai-factory/health-validation/toolkit/observations"
	"google.golang.org/protobuf/encoding/protojson"
)

func runNodeHealth(args []string, input io.Reader, output, stderr io.Writer) int {
	const usage = "usage: runai node-health [evaluate|run|collect|version]"
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 1
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprintln(output, usage)
		return 0
	case "evaluate":
		if err := evaluateNodeHealth(args[1:], input, output, stderr); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	default:
		return app.New().WithProgramName("runai node-health").WithStderrLogging().Run(args, output, stderr)
	}
}

func evaluateNodeHealth(args []string, input io.Reader, output, stderr io.Writer) error {
	flags := flag.NewFlagSet("runai node-health evaluate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	architecture := flags.String("architecture", "", "GPU architecture used to resolve checks and thresholds, such as GB200")
	filename := flags.String("file", "-", "path to a Health Validation ObservationBatch JSON file or - for stdin")
	node := flags.String("node-id", "", "node identifier to include in the verdict")
	executionContext := flags.String("execution-context", health.TenantGuest.String(), "Health Validation execution context")
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		return nil
	} else if err != nil {
		return err
	}
	if *architecture == "" || flags.NArg() != 0 {
		return errors.New("runai node-health evaluate requires --architecture and accepts flag arguments only")
	}
	execution, err := health.ExecutionContextFromName(*executionContext)
	if err != nil {
		return fmt.Errorf("parse health evaluation execution context: %w", err)
	}

	var data []byte
	if *filename == "-" {
		data, err = io.ReadAll(input)
	} else {
		data, err = os.ReadFile(*filename)
	}
	if err != nil {
		return fmt.Errorf("read node health observations: %w", err)
	}
	batch := &observation.ObservationBatch{}
	if err := protojson.Unmarshal(data, batch); err != nil {
		return fmt.Errorf("decode node health observations: %w", err)
	}
	if err := observation.ValidateBatch(batch); err != nil {
		return fmt.Errorf("validate node health observations: %w", err)
	}
	measurements := observations.ToMeasurements(batch.GetObservations())
	if len(measurements) == 0 {
		return errors.New("observation batch has no measurements supported by the health catalog")
	}
	checks := catalog.New(catalog.WithArchitecture(*architecture), catalog.WithExecutionContext(execution))
	verdict, err := checks.EvaluateAll(measurements...)
	if err != nil {
		return fmt.Errorf("evaluate node health observations: %w", err)
	}
	verdict.NodeID = *node
	encoder := json.NewEncoder(output)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(verdict); err != nil {
		return fmt.Errorf("write node health verdict: %w", err)
	}
	return nil
}
