/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package startup

import (
	"context"
	"fmt"

	"go.uber.org/zap/zapcore"

	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/constants"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/dra"
	scheme_init "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/common/scheme-init"
	scheme2 "github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/cmd/scheme"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/cachedclient"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/config"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/externalworkloads"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/kartacontroller"
	"github.com/dsx-ai-factory/run-ai/runai-cluster/cluster/external-workload-integrator/pkg/utils"
	"github.com/go-logr/zerologr"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	controllerCache "sigs.k8s.io/controller-runtime/pkg/cache"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/cache"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
)

type Options struct {
	Embedded bool
}

func Run(ctx context.Context, kube *rest.Config, options Options) error {
	if options.Embedded {
		cfg := config.Config()
		cfg.MetricsPort = "9403"
		cfg.IsolatedMetrics = true
	}
	for ctx.Err() == nil {
		err := run(ctx, kube, options.Embedded)
		if err != nil || !options.Embedded {
			return err
		}
	}
	return nil
}

func run(ctx context.Context, kube *rest.Config, embedded bool) error {
	initLogging(config.Config().UseDebugLogLevel)
	scheme := scheme_init.NewScheme()
	additionalRiGVKs, unregisteredRiGVKs := scheme2.InitScheme(scheme)
	kube = rest.CopyConfig(kube)
	kube.QPS = float32(config.Config().K8sClientConfigQPS)
	kube.Burst = config.Config().K8sClientConfigBurst
	managerOptions := ctrl.Options{
		Scheme:           scheme,
		LeaderElection:   config.Config().EnableLeaderElection,
		LeaderElectionID: "external-workload-int.run.ai",
		Cache: controllerCache.Options{
			ByObject: map[client.Object]controllerCache.ByObject{
				&corev1.ConfigMap{}: {
					Namespaces: map[string]controllerCache.Config{
						constants.NamespaceRunAi: {},
					},
				},
			},
		},
	}
	if embedded {
		managerOptions.Metrics = metricsserver.Options{BindAddress: "0"}
	}
	mgr, err := ctrl.NewManager(kube, managerOptions)
	if err != nil {
		return fmt.Errorf("configure external workload manager: %w", err)
	}
	ctrl.SetLogger(zerologr.New(&log.Logger))
	managerContext, cancel := context.WithCancel(ctx)
	defer cancel()
	if err := mgr.Add(manager.RunnableFunc(func(ctx context.Context) error {
		return runServiceLogic(ctx, cancel, mgr, kube, scheme, additionalRiGVKs, unregisteredRiGVKs)
	})); err != nil {
		return fmt.Errorf("register external workload integrator: %w", err)
	}
	return mgr.Start(managerContext)
}

func initLogging(useDebugLogLevel bool) {
	if !useDebugLogLevel {
		zerolog.SetGlobalLevel(zerolog.InfoLevel)
	} else {
		zerolog.SetGlobalLevel(zerolog.DebugLevel)
	}

	zapLoggerOpts := &zap.Options{
		Development:     useDebugLogLevel,
		StacktraceLevel: zapcore.LevelEnabler(zapcore.FatalLevel),
		TimeEncoder:     zapcore.TimeEncoderOfLayout("2006-01-02 15:04:05")}
	ctrl.SetLogger(zap.New(zap.UseFlagOptions(zapLoggerOpts)))
}

func filterCrd(crd *apiextensionsv1.CustomResourceDefinition, allowedGvks map[schema.GroupVersionKind]bool) bool {
	gvk, err := utils.GetGvkFromCrd(crd)
	if err != nil {
		log.Warn().Msgf("%s", err.Error())
		return false
	}
	_, found := allowedGvks[*gvk]
	return found
}

func runServiceLogic(managerContext context.Context, cancel context.CancelFunc, mgr ctrl.Manager,
	clientConfig *rest.Config, scheme *runtime.Scheme, additionalRiGVKs, unregisteredRiGVKs []schema.GroupVersionKind) error {
	log.Info().Msg("Starting Run:AI external-workload-integrator")
	writerClient, err := client.New(clientConfig, client.Options{
		Scheme: scheme,
	})
	if err != nil {
		return fmt.Errorf("create external workload writer: %w", err)
	}

	kubeClient, err := kubernetes.NewForConfig(clientConfig)
	if err != nil {
		return fmt.Errorf("create external workload Kubernetes client: %w", err)
	}

	cachedClient := cachedclient.NewCachedClient(managerContext, writerClient, clientConfig, scheme)
	draParser := dra.NewDRAParser(cachedClient, kubeClient)

	if err := setKartaController(managerContext, mgr, additionalRiGVKs, cachedClient); err != nil {
		return err
	}

	_ = externalworkloads.StartExternalWorkloadIntegrator(managerContext, managerContext.Done(),
		cachedClient, draParser, config.Config().AllowNonSupportedTypes, additionalRiGVKs)

	unexistingGvks := cachedClient.GetUnexistingGvks()
	for _, gvk := range unregisteredRiGVKs {
		unexistingGvks[gvk] = true
	}

	crdInformer := cachedClient.SetCrdInformer(managerContext, managerContext.Done())
	_, err = crdInformer.AddEventHandler(cache.FilteringResourceEventHandler{
		FilterFunc: func(obj interface{}) bool {
			crd, ok := obj.(*apiextensionsv1.CustomResourceDefinition)
			if !ok {
				return false
			}
			return filterCrd(crd, unexistingGvks)
		},
		Handler: cache.ResourceEventHandlerFuncs{
			AddFunc: func(obj interface{}) {
				gvk, innerErr := utils.GetGvkFromCrd(obj.(*apiextensionsv1.CustomResourceDefinition))
				if innerErr != nil {
					log.Warn().Msgf("%s", innerErr.Error())
					return
				}

				log.Info().Msgf("Detected new type in api server: <%s>, exiting...", gvk.String())
				cancel()
			},
		},
	})
	if err != nil {
		return fmt.Errorf("watch CRD changes: %w", err)
	} else {
		log.Info().Msgf("Added event handler for crds")
	}

	<-managerContext.Done()
	return nil
}

func setKartaController(managerContext context.Context, mgr ctrl.Manager, additionalGVKs []schema.GroupVersionKind, cachedClient cachedclient.CachedClient) error {
	kartaController := kartacontroller.NewKartaController(
		mgr.GetClient(),
		&kartacontroller.KartaControlParams{
			RBACUpdaterEnabled:       config.Config().WorkloadTypeRBACHandlerEnabled,
			ClusterRoleReadName:      config.Config().ClusterRoleReadNameForRBAC,
			ClusterRoleCrudName:      config.Config().ClusterRoleCrudNameForRBAC,
			RegisteredAdditionalGVKs: additionalGVKs,
			InformersApi:             cachedClient,
			CachedAdditionalGvksApi:  cachedClient,
		})
	err := kartaController.SetupWithManager(managerContext, mgr)
	if err != nil {
		return fmt.Errorf("start Karta controller: %w", err)
	}
	return nil
}
