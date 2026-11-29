/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package handlers

import (
	"testing"

	runaiv2 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/sdk/apis/run/v2"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestNamespacesByProjectID(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, corev1.AddToScheme(scheme))
	training := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{
		Name: "training", Labels: map[string]string{runaiv2.ProjectIdLabel: "7"},
	}}
	unmanaged := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "unmanaged"}}
	reader := fake.NewClientBuilder().WithScheme(scheme).WithObjects(training, unmanaged).Build()

	namespaces, err := namespacesByProjectID(reader)
	require.NoError(t, err)
	require.Equal(t, map[string]string{"7": "training"}, namespaces)

	duplicate := training.DeepCopy()
	duplicate.Name = "duplicate"
	reader = fake.NewClientBuilder().WithScheme(scheme).WithObjects(training, duplicate).Build()
	_, err = namespacesByProjectID(reader)
	require.ErrorContains(t, err, "project 7 labels more than one namespace")
}
