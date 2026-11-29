/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"
	"fmt"
	"strings"

	batchv1 "k8s.io/api/batch/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/dynamic"
)

const (
	schedulerKubernetes   = "kubernetes"
	schedulerKAI          = "kai"
	schedulerKueueVolcano = "kueue-volcano"
	kueueQueueLabel       = "kueue.x-k8s.io/queue-name"
	kaiQueueLabel         = "runai/queue"
)

type scheduler struct {
	name         string
	podScheduler string
	queue        string
}

func newScheduler(name, queue string) (scheduler, error) {
	var podScheduler string
	switch name {
	case schedulerKubernetes:
		podScheduler = "default-scheduler"
		if queue != "" {
			return scheduler{}, fmt.Errorf("--queue requires kai or kueue-volcano")
		}
	case schedulerKAI:
		podScheduler = "runai-scheduler"
	case schedulerKueueVolcano:
		podScheduler = "volcano"
	default:
		return scheduler{}, fmt.Errorf("unknown scheduler %q; use kubernetes, kai, or kueue-volcano", name)
	}
	if name != schedulerKubernetes {
		if problems := validation.IsDNS1123Subdomain(queue); len(problems) > 0 {
			return scheduler{}, fmt.Errorf("invalid or missing --queue: %s", strings.Join(problems, "; "))
		}
		if problems := validation.IsValidLabelValue(queue); len(problems) > 0 {
			return scheduler{}, fmt.Errorf("invalid --queue label: %s", strings.Join(problems, "; "))
		}
	}
	return scheduler{name: name, podScheduler: podScheduler, queue: queue}, nil
}

func (s scheduler) prepare(job *batchv1.Job) {
	job.Labels[backendLabel] = s.name
	job.Spec.Template.Spec.SchedulerName = s.podScheduler
	delete(job.Labels, kueueQueueLabel)
	delete(job.Labels, kaiQueueLabel)
	delete(job.Spec.Template.Labels, kueueQueueLabel)
	delete(job.Spec.Template.Labels, kaiQueueLabel)
	switch s.name {
	case schedulerKAI:
		job.Labels[kaiQueueLabel] = s.queue
		if job.Spec.Template.Labels == nil {
			job.Spec.Template.Labels = make(map[string]string)
		}
		job.Spec.Template.Labels[kaiQueueLabel] = s.queue
	case schedulerKueueVolcano:
		job.Labels[kueueQueueLabel] = s.queue
		// Prevent unscheduled jobs from creating Pods if the Kueue webhook is unavailable.
		// Once admitted, Kueue owns suspension of the Job.
		suspend := true
		job.Spec.Suspend = &suspend
	}
}

func (s scheduler) checkLocalQueue(ctx context.Context, client dynamic.Interface, namespace string) error {
	for _, version := range []string{"v1beta2", "v1beta1"} {
		resource := schema.GroupVersionResource{Group: "kueue.x-k8s.io", Version: version, Resource: "localqueues"}
		_, err := client.Resource(resource).Namespace(namespace).Get(ctx, s.queue, metav1.GetOptions{})
		if err == nil {
			return nil
		}
		if !apierrors.IsNotFound(err) {
			return fmt.Errorf("read Kueue LocalQueue %s/%s: %w", namespace, s.queue, err)
		}
	}
	return fmt.Errorf("Kueue LocalQueue %s/%s not found; install Kueue and create the queue first", namespace, s.queue)
}
