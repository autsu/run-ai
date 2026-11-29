/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"embed"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"

	api "github.com/dsx-ai-factory/run-ai/runai-clients/workloads-manager-client/generated"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

//go:embed web/*
var web embed.FS

func (w *workloads) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(rw http.ResponseWriter, r *http.Request) { http.ServeFileFS(rw, r, web, "web/index.html") })
	mux.HandleFunc("GET /local.js", func(rw http.ResponseWriter, r *http.Request) { http.ServeFileFS(rw, r, web, "web/local.js") })
	mux.HandleFunc("GET /local.css", func(rw http.ResponseWriter, r *http.Request) { http.ServeFileFS(rw, r, web, "web/local.css") })
	mux.HandleFunc("GET /health", func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /api/local/config", func(rw http.ResponseWriter, _ *http.Request) {
		writeJSON(rw, http.StatusOK, map[string]string{
			"namespace": w.namespace, "projectId": w.projectID, "scheduler": w.scheduler.name, "queue": w.scheduler.queue,
		})
	})
	mux.HandleFunc("GET /api/v1/workloads", w.listHTTP)
	mux.HandleFunc("POST /api/v2/workloads", w.submitHTTP)
	mux.HandleFunc("GET /api/v2/workloads/{id}", w.getHTTP)
	mux.HandleFunc("DELETE /api/v2/workloads/{id}", w.deleteHTTP)
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = strings.Trim(r.Host, "[]")
		}
		origin := r.Header.Get("Origin")
		if !isLoopback(host) || (origin != "" && origin != "http://"+r.Host) {
			http.Error(rw, "This server accepts requests from its local origin only", http.StatusForbidden)
			return
		}
		rw.Header().Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; frame-ancestors 'none'")
		rw.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(rw, r)
	})
}

func (w *workloads) submitHTTP(rw http.ResponseWriter, r *http.Request) {
	var request api.WorkloadV2CreateRequest
	if err := readJSON(rw, r, &request); err != nil {
		writeError(rw, err)
		return
	}
	var dryRun bool
	if value := r.URL.Query().Get("dryRun"); value != "" {
		var err error
		dryRun, err = strconv.ParseBool(value)
		if err != nil {
			writeError(rw, apierrors.NewBadRequest("dryRun must be a boolean"))
			return
		}
	}
	job, err := w.submit(r.Context(), request, dryRun)
	if err != nil {
		writeError(rw, err)
		return
	}
	response, err := w.v2Response(job)
	if err != nil {
		writeError(rw, err)
		return
	}
	if dryRun {
		response.Metadata.Id = ""
		if metadata, ok := response.WorkloadManifest["metadata"].(map[string]interface{}); ok {
			if labels, ok := metadata["labels"].(map[string]interface{}); ok {
				delete(labels, workloadIDLabel)
			}
		}
	}
	writeJSON(rw, http.StatusAccepted, response)
}

func (w *workloads) listHTTP(rw http.ResponseWriter, r *http.Request) {
	items, err := w.list(r.Context())
	if err != nil {
		writeError(rw, err)
		return
	}
	writeJSON(rw, http.StatusOK, struct {
		Workloads []workloadSummary `json:"workloads"`
	}{Workloads: items})
}

func (w *workloads) getHTTP(rw http.ResponseWriter, r *http.Request) {
	job, err := w.byID(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(rw, err)
		return
	}
	response, err := w.v2Response(job)
	if err != nil {
		writeError(rw, err)
		return
	}
	writeJSON(rw, http.StatusOK, api.WorkloadV2GetResponse{Workload: response})
}

func (w *workloads) deleteHTTP(rw http.ResponseWriter, r *http.Request) {
	job, err := w.byID(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(rw, err)
		return
	}
	response, err := w.v2Response(job)
	if err != nil {
		writeError(rw, err)
		return
	}
	background := metav1.DeletePropagationBackground
	if err := w.jobs.Delete(r.Context(), job.Name, metav1.DeleteOptions{
		PropagationPolicy: &background,
		Preconditions:     &metav1.Preconditions{UID: &job.UID},
	}); err != nil {
		writeError(rw, err)
		return
	}
	response.DesiredPhase = api.DESIREDPHASE_DELETED
	writeJSON(rw, http.StatusAccepted, response)
}

func readJSON(w http.ResponseWriter, r *http.Request, dest any) error {
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType != "application/json" {
		return apierrors.NewBadRequest("Content-Type must be application/json")
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	decoder.DisallowUnknownFields()
	decoder.UseNumber()
	if err := decoder.Decode(dest); err != nil {
		return apierrors.NewBadRequest(err.Error())
	}
	if err := decoder.Decode(new(json.RawMessage)); !errors.Is(err, io.EOF) {
		return apierrors.NewBadRequest("request must contain a single JSON object")
	}
	return nil
}

func writeError(w http.ResponseWriter, err error) {
	code, message := http.StatusInternalServerError, "Run:ai Local could not complete the request"
	var status apierrors.APIStatus
	if errors.As(err, &status) && status.Status().Code >= 400 {
		code, message = int(status.Status().Code), status.Status().Message
	} else {
		log.Print(err)
	}
	writeJSON(w, code, []api.SubmissionErrorV2{{Code: int32(code), Message: message}})
}

func writeJSON(w http.ResponseWriter, code int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("write HTTP response: %v", err)
	}
}
