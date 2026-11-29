/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	dbconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/config"
)

func postgresConfig() (dbconfig.Config, error) {
	var cfg dbconfig.Config
	cfg.SetDefaults()
	cfg.Connection.Host = os.Getenv("DB_HOST")
	cfg.Connection.User = os.Getenv("DB_USER")
	cfg.Connection.Password = os.Getenv("DB_PASSWORD")
	if cfg.Connection.Host == "" || cfg.Connection.User == "" {
		return cfg, fmt.Errorf("DB_HOST and DB_USER are required")
	}
	if value := os.Getenv("DB_NAME"); value != "" {
		cfg.Connection.Name = value
	}
	if value := os.Getenv("DB_PORT"); value != "" {
		port, err := strconv.Atoi(value)
		if err != nil || port < 1 || port > 65535 {
			return cfg, fmt.Errorf("DB_PORT must be a TCP port")
		}
		cfg.Connection.Port = port
	}
	if value := os.Getenv("DB_SSL_MODE"); value != "" {
		cfg.Connection.SslMode = dbconfig.SslMode(value)
	}
	return cfg, nil
}

func openServiceDB(base dbconfig.Config, name, schema string, source fs.FS) (*runaidb.Instance, error) {
	directory, err := os.MkdirTemp("", "runai-migrations-*")
	if err != nil {
		return nil, fmt.Errorf("create migration directory: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(directory); err != nil {
			fmt.Fprintf(os.Stderr, "clean migration directory: %v\n", err)
		}
	}()
	entries, err := fs.ReadDir(source, "up")
	if err != nil {
		return nil, fmt.Errorf("read %s migrations: %w", name, err)
	}
	upDirectory := filepath.Join(directory, "up")
	if err := os.Mkdir(upDirectory, 0700); err != nil {
		return nil, fmt.Errorf("create up migration directory: %w", err)
	}
	for _, entry := range entries {
		data, err := fs.ReadFile(source, "up/"+entry.Name())
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", entry.Name(), err)
		}
		if err := os.WriteFile(filepath.Join(upDirectory, entry.Name()), data, 0600); err != nil {
			return nil, fmt.Errorf("stage migration %s: %w", entry.Name(), err)
		}
	}
	base.ServiceName = name
	base.Connection.Schema = schema
	base.Migration.Files = "file://" + directory
	// The standalone workload services use the configured PostgreSQL role.
	useServiceSession := false
	base.UseServiceSession = &useServiceSession
	return runaidb.OpenInstance(base)
}
