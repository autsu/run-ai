/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	api "github.com/dsx-ai-factory/run-ai/runai-clients/workloads-manager-client/generated"
	"github.com/stretchr/testify/require"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

const manifest = `apiVersion: batch/v1
kind: Job
metadata:
  name: train
spec:
  template:
    spec:
      schedulerName: original-scheduler
      restartPolicy: Never
      containers:
        - name: train
          image: busybox:1.37
          command: ["true"]
`

func TestLocalWorkloadLifecycle(t *testing.T) {
	for _, tc := range []struct {
		backend, queue, scheduler, phase string
	}{
		{schedulerKubernetes, "", "default-scheduler", "Creating"},
		{schedulerKAI, "project-queue", "runai-scheduler", "Creating"},
		{schedulerKueueVolcano, "local-queue", "volcano", "Pending"},
	} {
		t.Run(tc.backend, func(t *testing.T) {
			backend, err := newScheduler(tc.backend, tc.queue)
			require.NoError(t, err)
			client := fake.NewSimpleClientset(&batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: "unrelated", Namespace: "demo"}})
			jobs := client.BatchV1().Jobs("demo")
			app := &workloads{jobs: jobs, namespace: "demo", projectID: "1", scheduler: backend}
			handler := app.routes()
			project := "1"
			encoded := base64.StdEncoding.EncodeToString([]byte(manifest))
			payload, err := json.Marshal(api.WorkloadV2CreateRequest{
				Metadata:              api.WorkloadV2MetadataCreateParams{ProjectId: &project},
				ManifestBase64Encoded: &encoded,
			})
			require.NoError(t, err)
			created := runRequest(t, handler, "POST", "/api/v2/workloads", string(payload), http.StatusAccepted)
			var workload api.WorkloadV2
			require.NoError(t, json.Unmarshal(created, &workload))
			require.NotEmpty(t, workload.Metadata.Id)
			require.Equal(t, api.DESIREDPHASE_RUNNING, workload.DesiredPhase)
			job, err := jobs.Get(t.Context(), "train", metav1.GetOptions{})
			require.NoError(t, err)
			require.Equal(t, tc.scheduler, job.Spec.Template.Spec.SchedulerName)
			if tc.backend == schedulerKueueVolcano {
				require.Equal(t, tc.queue, job.Labels[kueueQueueLabel])
				require.True(t, *job.Spec.Suspend)
			}
			if tc.backend == schedulerKAI {
				require.Equal(t, tc.queue, job.Spec.Template.Labels[kaiQueueLabel])
			}

			// A fresh process must see the same records and backend after a switch.
			app = &workloads{jobs: jobs, namespace: "demo", projectID: "1", scheduler: scheduler{name: schedulerKubernetes}}
			handler = app.routes()
			require.Equal(t, tc.phase, listOne(t, handler).Phase)
			path := "/api/v2/workloads/" + workload.Metadata.Id
			details := runRequest(t, handler, "GET", path, "", http.StatusOK)
			var response api.WorkloadV2GetResponse
			require.NoError(t, json.Unmarshal(details, &response))
			require.Equal(t, workload.RawManifest, response.Workload.RawManifest)

			job.Spec.Suspend = new(bool)
			job.Status.Ready = new(int32)
			*job.Status.Ready = 1
			job, err = jobs.Update(t.Context(), job, metav1.UpdateOptions{})
			require.NoError(t, err)
			require.Equal(t, "Running", listOne(t, handler).Phase)
			job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
			_, err = jobs.UpdateStatus(t.Context(), job, metav1.UpdateOptions{})
			require.NoError(t, err)
			require.Equal(t, "Completed", listOne(t, handler).Phase)
			runRequest(t, handler, "DELETE", path, "", http.StatusAccepted)
			runRequest(t, handler, "GET", path, "", http.StatusNotFound)
		})
	}
}

func TestLocalWorkloadRejectsForeignRequests(t *testing.T) {
	app := &workloads{}
	request := httptest.NewRequest("GET", "http://127.0.0.1/health", nil)
	request.Header.Set("Origin", "http://foreign.test")
	response := httptest.NewRecorder()
	app.routes().ServeHTTP(response, request)
	require.Equal(t, http.StatusForbidden, response.Code)
	runRequest(t, app.routes(), "POST", "/api/v2/workloads", `{"metadata":{},"manifest":{"apiVersion":"apps/v1","kind":"Deployment"}}`, http.StatusBadRequest)
}

func listOne(t *testing.T, handler http.Handler) workloadSummary {
	t.Helper()
	var list struct{ Workloads []workloadSummary }
	require.NoError(t, json.Unmarshal(runRequest(t, handler, "GET", "/api/v1/workloads", "", http.StatusOK), &list))
	require.Len(t, list.Workloads, 1)
	return list.Workloads[0]
}

func runRequest(t *testing.T, handler http.Handler, method, path, body string, code int) []byte {
	t.Helper()
	request := httptest.NewRequest(method, "http://127.0.0.1"+path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	require.Equal(t, code, response.Code, response.Body.String())
	return response.Body.Bytes()
}
