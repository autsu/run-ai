/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package startup

import (
	"context"
	"fmt"
	"strings"
	"time"

	rcpconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/go-logr/zerologr"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	identitymanagerclient "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/client"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/agent/pkg"
	backendclient "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/agent/pkg/backend-client"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/agent/pkg/config"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/agent/pkg/validator"
	scheme_init "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/scheme-init"
	dp "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/workload-controller/pkg/api/distributedpolicy/v2alpha1"
	infp "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/workload-controller/pkg/api/inferencepolicy/v2alpha1"
	ip "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/workload-controller/pkg/api/interactivepolicy/v2alpha1"
	tp "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/workload-controller/pkg/api/trainingpolicy/v2alpha1"
	kartav1alpha1 "github.com/run-ai/karta/pkg/api/runai/v1alpha1"

	dinfw "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/workload-controller/pkg/api/distributedinferenceworkload/v1alpha1"
	dw "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/workload-controller/pkg/api/distributedworkload/v2alpha1"
	infw "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/workload-controller/pkg/api/inferenceworkload/v2alpha1"
	iw "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/workload-controller/pkg/api/interactiveworkload/v2alpha1"
	tw "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/workload-controller/pkg/api/trainingworkload/v2alpha1"
	kaiv1alpha1 "github.com/kai-scheduler/KAI-scheduler/pkg/apis/kai/v1alpha1"
	kaiorg "github.com/kai-scheduler/kai-resource-management-api/kai/v1alpha1"
	rbacv1 "k8s.io/api/rbac/v1"
	resourcev1 "k8s.io/api/resource/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/webhook"
)

func Configure(secretFile, endpoint string) error {
	if secretFile != "" {
		if err := rcpconfig.SetSecretConfigFile(secretFile); err != nil {
			return fmt.Errorf("read Agent secret configuration: %w", err)
		}
	}
	if err := rcpconfig.Register[*config.AgentConfig](); err != nil {
		return err
	}
	cfg := *config.Config()
	if endpoint != "" {
		cfg.RunaiApiEndPoint = endpoint
	}
	if cfg.ClusterUuid == "" || cfg.ClientName == "" || cfg.ClientSecret == "" || cfg.RunaiApiEndPoint == "" {
		return fmt.Errorf("Agent requires CLUSTER_ID, CLIENT_NAME, CLIENT_SECRET and ENDPOINT")
	}
	if cfg.AgentSyncIntervalMillis <= 0 {
		return fmt.Errorf("AGENT_SYNC_INTERVAL_MILLIS must be positive")
	}
	return rcpconfig.Set(&cfg)
}

type Options struct {
	ControllerMetricsAddress string
	RetryAuthentication      bool
}

func Run(ctx context.Context, kube *rest.Config, options Options) error {
	cfg := config.Config()
	scheme := scheme_init.NewScheme()
	initSchemeAndLogging(scheme)
	log.Info().Msg("Starting Run:AI Agent")
	ctrl.SetLogger(zerologr.New(&log.Logger))
	kube = rest.CopyConfig(kube)
	kube.QPS = float32(cfg.K8sClientConfigQPS)
	kube.Burst = cfg.K8sClientConfigBurst
	mgr, err := ctrl.NewManager(kube, ctrl.Options{
		Scheme:           scheme,
		LeaderElection:   cfg.EnableLeaderElection,
		LeaderElectionID: "agent.run.ai",
		Metrics:          metricsserver.Options{BindAddress: options.ControllerMetricsAddress},
	})
	if err != nil {
		return fmt.Errorf("configure Agent manager: %w", err)
	}
	if err := registerValidatingWebhooks(mgr); err != nil {
		return err
	}
	if err := mgr.Add(manager.RunnableFunc(func(ctx context.Context) error {
		auth, err := authenticate(ctx, cfg, options.RetryAuthentication)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("authenticate Agent: %w", err)
		}
		backend := backendclient.NewBackendClient(cfg.RunaiApiEndPoint, &backendclient.Options{
			UseDebugLogLevel: cfg.UseDebugLogLevel, HttpClient: auth.HttpClient(),
		})
		kubeClient, err := client.New(kube, client.Options{Scheme: scheme})
		if err != nil {
			return fmt.Errorf("create Agent Kubernetes client: %w", err)
		}
		agent := pkg.NewRunaiAgent(backend, kubeClient, mgr.GetCache(), cfg.AgentSyncIntervalMillis)
		if err := agent.Start(ctx); err != nil {
			return err
		}
		<-ctx.Done()
		return nil
	})); err != nil {
		return fmt.Errorf("add Agent synchronizer: %w", err)
	}
	return mgr.Start(ctx)
}

func authenticate(ctx context.Context, cfg *config.AgentConfig, retry bool) (*identitymanagerclient.AuthnManager, error) {
	idmClient := identitymanagerclient.NewIdmClient(cfg.RunaiApiEndPoint)
	options := identitymanagerclient.AuthnManagerConfig{
		ClientId: cfg.ClientName, ClientSecret: cfg.ClientSecret, IdmClient: idmClient,
	}
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		requestCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		auth, err := identitymanagerclient.NewAuthnManager(requestCtx, options)
		cancel()
		if err == nil {
			return auth, nil
		}
		if !retry {
			return nil, err
		}
		log.Warn().Err(err).Msg("Agent authentication failed")
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
	return nil, ctx.Err()
}

func initSchemeAndLogging(scheme *runtime.Scheme) {
	initLogging(config.Config().UseDebugLogLevel)

	_ = rbacv1.AddToScheme(scheme)

	_ = tp.AddToScheme(scheme)
	_ = ip.AddToScheme(scheme)
	_ = dp.AddToScheme(scheme)
	_ = infp.AddToScheme(scheme)
	_ = kaiv1alpha1.AddToScheme(scheme)
	_ = kaiorg.AddToScheme(scheme)

	_ = iw.AddToScheme(scheme)
	_ = tw.AddToScheme(scheme)
	_ = dw.AddToScheme(scheme)
	_ = infw.AddToScheme(scheme)
	_ = dinfw.AddToScheme(scheme)
	_ = kartav1alpha1.AddToScheme(scheme)

	_ = resourcev1.AddToScheme(scheme)
}

func initLogging(useDebugLogLevel bool) {
	if !useDebugLogLevel {
		zerolog.SetGlobalLevel(zerolog.InfoLevel)
	} else {
		zerolog.SetGlobalLevel(zerolog.DebugLevel)
	}
}

// registerValidatingWebhooks wires all validating webhooks hosted by the agent
// onto a single TLS webhook server (cert from init-ca, port from config). The
// server is added as a non-leader-election runnable so every replica serves
// admission traffic, independently of which replica runs the agent sync loop.
//
// Registered paths:
//   - /validate-project      -> projects / departments
func registerValidatingWebhooks(mgr ctrl.Manager) error {
	allowedServiceAccounts := splitAndTrim(config.Config().AllowedServiceAccounts)
	projectHandler := validator.NewProjectValidator(mgr.GetClient(), mgr.GetAPIReader(), allowedServiceAccounts)

	webhookServer := webhook.NewServer(webhook.Options{
		Port:    config.Config().WebhookPort,
		CertDir: config.Config().CertDir,
	})
	webhookServer.Register("/validate-project", &webhook.Admission{Handler: projectHandler})

	if err := mgr.Add(webhookServer); err != nil {
		return fmt.Errorf("add project validation webhook: %w", err)
	}
	return nil
}

// splitAndTrim splits a comma-separated list, trimming whitespace and dropping empty entries.
func splitAndTrim(value string) []string {
	var result []string
	for _, part := range strings.Split(value, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}
