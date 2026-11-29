/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package runaidb

import (
	"context"
	"errors"
	"fmt"

	dbconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/internal/dbinit"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/orm"
)

// Instance owns the connections for one service and its database schema.
// The service that opens an Instance closes it after its requests and workers stop.
type Instance struct {
	primary orm.DB
	reader  orm.ReadDB
}

// OpenInstance opens a database without registering configuration or connections
// in the process-wide registry. The caller supplies a complete service configuration.
func OpenInstance(conf dbconfig.Config) (*Instance, error) {
	return openInstance(conf, dbinit.NewInitializer())
}

func openInstance(conf dbconfig.Config, initializer DBInitializer) (*Instance, error) {
	conf.ApplyReadConnectionFallback()
	primary, err := initializer.InitializeDB(&conf)
	if err != nil {
		return nil, fmt.Errorf("open schema %q: %w", conf.Connection.Schema, err)
	}
	instance := &Instance{primary: primary}
	if conf.HasReadReplica() {
		instance.reader, err = initializer.InitializeReadDB(&conf)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("open read replica for schema %q: %w", conf.Connection.Schema, err), instance.Close())
		}
	}
	return instance, nil
}

func (i *Instance) Close() error {
	err := i.primary.Close()
	if i.reader != nil {
		err = errors.Join(err, i.reader.Close())
	}
	return err
}

type instanceKey struct{}

// WithInstance selects a service's database for a request or background worker.
func WithInstance(ctx context.Context, instance *Instance) context.Context {
	return context.WithValue(ctx, instanceKey{}, instance)
}

// DBForContext resolves the primary database of the current service.
// Standalone services continue to use the database initialized by Init.
func DBForContext(ctx context.Context) orm.DB {
	if instance, ok := ctx.Value(instanceKey{}).(*Instance); ok && instance != nil {
		return instance.primary
	}
	return DB()
}

// ReadDBForContext resolves the optional replica of the current service.
func ReadDBForContext(ctx context.Context) (orm.ReadDB, error) {
	if instance, ok := ctx.Value(instanceKey{}).(*Instance); ok && instance != nil {
		if instance.reader == nil {
			return nil, errors.New("read DB is not initialized")
		}
		return instance.reader, nil
	}
	return ReadDB()
}
