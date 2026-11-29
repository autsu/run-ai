/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	api "github.com/dsx-ai-factory/run-ai/runai-clients/workloads-manager-client/generated"
	"github.com/google/uuid"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/apimachinery/pkg/util/yaml"
	batchclient "k8s.io/client-go/kubernetes/typed/batch/v1"
)

const (
	managedLabel          = "local.run.ai/managed"
	workloadIDLabel       = "local.run.ai/workload-id"
	backendLabel          = "local.run.ai/scheduler"
	rawManifestAnnotation = "local.run.ai/raw-manifest"
	clusterID             = "local"
)

var jobResource = schema.GroupResource{Group: "batch", Resource: "jobs"}

type workloads struct {
	jobs      batchclient.JobInterface
	namespace string
	projectID string
	scheduler scheduler
}

type workloadSummary struct {
	ID                string           `json:"id"`
	Name              string           `json:"name"`
	ProjectID         string           `json:"projectId"`
	ClusterID         string           `json:"clusterId"`
	Namespace         string           `json:"namespace"`
	Phase             string           `json:"phase"`
	PhaseMessage      string           `json:"phaseMessage,omitempty"`
	DesiredPhase      api.DesiredPhase `json:"desiredPhase"`
	SchedulingBackend string           `json:"schedulingBackend"`
	SchedulerName     string           `json:"schedulerName"`
	CreatedAt         time.Time        `json:"createdAt"`
}

func (w *workloads) submit(ctx context.Context, request api.WorkloadV2CreateRequest, dryRun bool) (*batchv1.Job, error) {
	if project := request.Metadata.GetProjectId(); project != "" && project != w.projectID {
		return nil, apierrors.NewBadRequest(fmt.Sprintf("this process serves project %q", w.projectID))
	}
	if cluster := request.Metadata.GetClusterId(); cluster != "" && cluster != clusterID {
		return nil, apierrors.NewBadRequest(fmt.Sprintf("this process serves cluster %q", clusterID))
	}
	job, raw, err := decodeManifest(request)
	if err != nil {
		return nil, apierrors.NewBadRequest(err.Error())
	}
	if job.Namespace != "" && job.Namespace != w.namespace {
		return nil, apierrors.NewBadRequest(fmt.Sprintf("job namespace must be %q", w.namespace))
	}
	name, prefix, err := jobName(request.Metadata, job.ObjectMeta)
	if err != nil {
		return nil, apierrors.NewBadRequest(err.Error())
	}
	job.ObjectMeta = metav1.ObjectMeta{
		Name:         name,
		GenerateName: prefix,
		Namespace:    w.namespace,
		Labels:       job.Labels,
		Annotations:  job.Annotations,
	}
	if job.Labels == nil {
		job.Labels = make(map[string]string)
	}
	if job.Annotations == nil {
		job.Annotations = make(map[string]string)
	}
	job.Status = batchv1.JobStatus{}
	job.Labels[managedLabel] = "true"
	job.Labels[workloadIDLabel] = uuid.NewString()
	job.Annotations[rawManifestAnnotation] = string(raw)
	w.scheduler.prepare(job)

	options := metav1.CreateOptions{FieldValidation: metav1.FieldValidationStrict}
	if dryRun {
		options.DryRun = []string{metav1.DryRunAll}
	}
	return w.jobs.Create(ctx, job, options)
}

func decodeManifest(request api.WorkloadV2CreateRequest) (*batchv1.Job, []byte, error) {
	if (request.Manifest == nil) == (request.GetManifestBase64Encoded() == "") {
		return nil, nil, errors.New("provide exactly one of manifest and manifestBase64Encoded")
	}
	var jsonManifest json.RawMessage
	if request.Manifest != nil {
		var err error
		jsonManifest, err = json.Marshal(request.Manifest)
		if err != nil {
			return nil, nil, fmt.Errorf("encode manifest: %w", err)
		}
	} else {
		data, err := base64.StdEncoding.DecodeString(request.GetManifestBase64Encoded())
		if err != nil {
			return nil, nil, fmt.Errorf("decode base64 manifest: %w", err)
		}
		decoder := yaml.NewYAMLOrJSONDecoder(bytes.NewReader(data), 4096)
		if err := decoder.Decode(&jsonManifest); err != nil {
			return nil, nil, fmt.Errorf("decode YAML manifest: %w", err)
		}
		if err := decoder.Decode(new(json.RawMessage)); !errors.Is(err, io.EOF) {
			return nil, nil, errors.New("provide a single YAML or JSON Job document")
		}
	}

	var job batchv1.Job
	decoder := json.NewDecoder(bytes.NewReader(jsonManifest))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&job); err != nil {
		return nil, nil, fmt.Errorf("decode batch/v1 Job: %w", err)
	}
	if job.APIVersion != "batch/v1" || job.Kind != "Job" {
		return nil, nil, errors.New("this local entry point supports batch/v1 Job")
	}
	return &job, jsonManifest, nil
}

func jobName(metadata api.WorkloadV2MetadataCreateParams, manifest metav1.ObjectMeta) (name, prefix string, err error) {
	name = metadata.GetName()
	if name == "" {
		name = manifest.Name
	}
	prefix = strings.TrimSuffix(manifest.GenerateName, "-")
	if metadata.GetUseGivenNameAsPrefix() {
		prefix, name = name, ""
	}
	if name != "" {
		prefix = ""
	}
	if problems := validation.IsDNS1123Label(name + prefix); len(problems) > 0 {
		return "", "", fmt.Errorf("invalid workload name: %s", strings.Join(problems, "; "))
	}
	if prefix != "" {
		prefix += "-"
	}
	return name, prefix, nil
}

func (w *workloads) byID(ctx context.Context, id string) (*batchv1.Job, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return nil, apierrors.NewBadRequest("workload ID must be a UUID")
	}
	selector := labels.SelectorFromSet(labels.Set{managedLabel: "true", workloadIDLabel: parsed.String()})
	list, err := w.jobs.List(ctx, metav1.ListOptions{LabelSelector: selector.String()})
	if err != nil {
		return nil, err
	}
	switch len(list.Items) {
	case 0:
		return nil, apierrors.NewNotFound(jobResource, id)
	case 1:
		return &list.Items[0], nil
	default:
		return nil, apierrors.NewConflict(jobResource, id, errors.New("multiple Jobs use this workload ID"))
	}
}

func (w *workloads) list(ctx context.Context) ([]workloadSummary, error) {
	// Match the label's presence as well as the managed marker, excluding unrelated Jobs.
	selector := managedLabel + "=true," + workloadIDLabel
	list, err := w.jobs.List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return nil, err
	}
	result := make([]workloadSummary, 0, len(list.Items))
	for i := range list.Items {
		result = append(result, w.summary(&list.Items[i]))
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].CreatedAt.Equal(result[j].CreatedAt) {
			return result[i].Name < result[j].Name
		}
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	return result, nil
}

func (w *workloads) summary(job *batchv1.Job) workloadSummary {
	desired, phase, message := jobState(job)
	return workloadSummary{
		ID:                job.Labels[workloadIDLabel],
		Name:              job.Name,
		ProjectID:         w.projectID,
		ClusterID:         clusterID,
		Namespace:         job.Namespace,
		Phase:             phase,
		PhaseMessage:      message,
		DesiredPhase:      desired,
		SchedulingBackend: job.Labels[backendLabel],
		SchedulerName:     job.Spec.Template.Spec.SchedulerName,
		CreatedAt:         job.CreationTimestamp.Time,
	}
}

func jobState(job *batchv1.Job) (api.DesiredPhase, string, string) {
	if job.DeletionTimestamp != nil {
		return api.DESIREDPHASE_DELETED, "Deleting", ""
	}
	for _, condition := range job.Status.Conditions {
		if condition.Status != corev1.ConditionTrue {
			continue
		}
		switch condition.Type {
		case batchv1.JobComplete:
			return api.DESIREDPHASE_RUNNING, "Completed", condition.Message
		case batchv1.JobFailed:
			return api.DESIREDPHASE_RUNNING, "Failed", condition.Message
		}
	}
	if job.Spec.Suspend != nil && *job.Spec.Suspend {
		if job.Labels[backendLabel] == schedulerKueueVolcano {
			return api.DESIREDPHASE_RUNNING, "Pending", "Waiting for Kueue admission"
		}
		return api.DESIREDPHASE_STOPPED, "Stopped", "Job is suspended"
	}
	if job.Status.Ready != nil && *job.Status.Ready > 0 {
		return api.DESIREDPHASE_RUNNING, "Running", ""
	}
	if job.Status.StartTime == nil && job.Status.Active == 0 {
		return api.DESIREDPHASE_RUNNING, "Creating", ""
	}
	return api.DESIREDPHASE_RUNNING, "Pending", "Waiting for Pods to become ready"
}

func (w *workloads) v2Response(job *batchv1.Job) (api.WorkloadV2, error) {
	group := "batch"
	summary := w.summary(job)
	response := api.WorkloadV2{
		Metadata: api.WorkloadV2Metadata{
			Id:          summary.ID,
			Name:        summary.Name,
			Gvk:         api.GVK{Group: *api.NewNullableString(&group), Version: "v1", Kind: "Job"},
			ProjectId:   w.projectID,
			ProjectName: w.namespace,
			ClusterId:   clusterID,
			CreatedAt:   summary.CreatedAt,
			UpdatedAt:   summary.CreatedAt,
		},
		DesiredPhase: summary.DesiredPhase,
	}
	if err := json.Unmarshal([]byte(job.Annotations[rawManifestAnnotation]), &response.RawManifest); err != nil {
		return api.WorkloadV2{}, fmt.Errorf("read the original manifest: %w", err)
	}
	manifest := job.DeepCopy()
	manifest.APIVersion = "batch/v1"
	manifest.Kind = "Job"
	manifest.ObjectMeta = metav1.ObjectMeta{
		Name:        job.Name,
		Namespace:   job.Namespace,
		Labels:      manifest.Labels,
		Annotations: manifest.Annotations,
	}
	delete(manifest.Annotations, rawManifestAnnotation)
	manifest.Status = batchv1.JobStatus{}
	data, err := json.Marshal(manifest)
	if err != nil {
		return api.WorkloadV2{}, fmt.Errorf("encode effective manifest: %w", err)
	}
	if err := json.Unmarshal(data, &response.WorkloadManifest); err != nil {
		return api.WorkloadV2{}, fmt.Errorf("decode effective manifest: %w", err)
	}
	delete(response.WorkloadManifest, "status")
	return response, nil
}
