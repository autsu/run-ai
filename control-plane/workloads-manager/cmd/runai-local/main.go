/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/dynamic"
	batchclient "k8s.io/client-go/kubernetes/typed/batch/v1"
	"k8s.io/client-go/tools/clientcmd"
)

type options struct {
	listen      string
	kubeconfig  string
	kubeContext string
	namespace   string
	projectID   string
	scheduler   string
	queue       string
}

func main() {
	var opts options
	flag.StringVar(&opts.listen, "listen", "127.0.0.1:8080", "local HTTP address (loopback only)")
	flag.StringVar(&opts.kubeconfig, "kubeconfig", "", "path to kubeconfig; defaults to kubectl's loading rules")
	flag.StringVar(&opts.kubeContext, "context", "", "kubeconfig context")
	flag.StringVar(&opts.namespace, "namespace", "runai-local", "existing Kubernetes namespace for the local project")
	flag.StringVar(&opts.projectID, "project-id", "1", "Run:ai project ID assigned to this namespace")
	flag.StringVar(&opts.scheduler, "scheduler", "kubernetes", "kubernetes, kai, or kueue-volcano")
	flag.StringVar(&opts.queue, "queue", "", "Kueue LocalQueue or existing KAI project queue, depending on the scheduler")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, opts); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, opts options) error {
	host, _, err := net.SplitHostPort(opts.listen)
	if err != nil || !isLoopback(host) {
		return errors.New("listen must be a loopback address such as 127.0.0.1:8080")
	}
	if problems := validation.IsDNS1123Label(opts.namespace); len(problems) > 0 {
		return fmt.Errorf("invalid namespace: %s", strings.Join(problems, "; "))
	}
	if strings.TrimSpace(opts.projectID) == "" {
		return errors.New("project-id is required")
	}
	scheduling, err := newScheduler(opts.scheduler, opts.queue)
	if err != nil {
		return err
	}

	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	rules.ExplicitPath = opts.kubeconfig
	config, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules,
		&clientcmd.ConfigOverrides{CurrentContext: opts.kubeContext}).ClientConfig()
	if err != nil {
		return fmt.Errorf("load kubeconfig: %w", err)
	}
	config.Timeout = 12 * time.Second
	batch, err := batchclient.NewForConfig(config)
	if err != nil {
		return fmt.Errorf("create Kubernetes Job client: %w", err)
	}
	if scheduling.name == schedulerKueueVolcano {
		client, err := dynamic.NewForConfig(config)
		if err != nil {
			return fmt.Errorf("create Kueue client: %w", err)
		}
		if err := scheduling.checkLocalQueue(ctx, client, opts.namespace); err != nil {
			return err
		}
	}

	app := &workloads{
		jobs:      batch.Jobs(opts.namespace),
		namespace: opts.namespace,
		projectID: opts.projectID,
		scheduler: scheduling,
	}
	listener, err := net.Listen("tcp", opts.listen)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	server := &http.Server{
		Handler:           app.routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	finished := make(chan error, 1)
	go func() { finished <- server.Serve(listener) }()
	log.Printf("Run:ai Local is listening at http://%s (namespace %s, scheduler %s)", listener.Addr(), opts.namespace, scheduling.name)
	select {
	case err := <-finished:
		return err
	case <-ctx.Done():
		stopContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(stopContext); err != nil {
			return fmt.Errorf("shut down local server: %w", err)
		}
		return nil
	}
}

func isLoopback(host string) bool {
	return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}
