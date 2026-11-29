/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package runaidb

import (
	"errors"
	"testing"

	dbconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/mocks"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/orm"
	ormmocks "github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb/orm/mocks"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestOpenInstancesKeepServiceDatabasesSeparate(t *testing.T) {
	defaultDB := DB()
	workloads := orm.NewDB(nil, nil)
	manager := orm.NewDB(nil, nil)
	initializer := mocks.NewDBInitializer(t)
	configFor := func(schema string) *dbconfig.Config {
		return &dbconfig.Config{Connection: dbconfig.ConnectionConfig{Schema: schema}}
	}
	initializer.On("InitializeDB", configFor("workloads")).Return(workloads, nil).Once()
	initializer.On("InitializeDB", configFor("workloads_manager")).Return(manager, nil).Once()

	workloadsDB, err := openInstance(*configFor("workloads"), initializer)
	require.NoError(t, err)
	managerDB, err := openInstance(*configFor("workloads_manager"), initializer)
	require.NoError(t, err)

	workloadCtx := WithInstance(t.Context(), workloadsDB)
	managerCtx := WithInstance(workloadCtx, managerDB)
	require.Same(t, workloads, DBForContext(workloadCtx))
	require.Same(t, manager, DBForContext(managerCtx))
	require.Equal(t, defaultDB, DBForContext(t.Context()))
	_, err = ReadDBForContext(managerCtx)
	require.ErrorContains(t, err, "read DB is not initialized")
}

func TestOpenInstanceClosesPrimaryWhenReplicaFails(t *testing.T) {
	primary := ormmocks.NewDB(t)
	primary.EXPECT().Close().Return(nil).Once()
	initializer := mocks.NewDBInitializer(t)
	initializer.On("InitializeDB", mock.Anything).Return(primary, nil).Once()
	failure := errors.New("read database unavailable")
	initializer.On("InitializeReadDB", mock.Anything).Return(nil, failure).Once()

	instance, err := openInstance(dbconfig.Config{ReadConnection: dbconfig.ReadConnectionConfig{Host: "replica"}}, initializer)
	require.ErrorIs(t, err, failure)
	require.Nil(t, instance)
}
