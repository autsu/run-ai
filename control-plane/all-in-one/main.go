/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package main

import (
	"context"
	"crypto/fips140"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	authclient "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/client"
	authconfig "github.com/dsx-ai-factory/run-ai/control-plane/authorization/pkg/config"
	clusterconfig "github.com/dsx-ai-factory/run-ai/control-plane/cluster-service/pkg/config"
	idmconfig "github.com/dsx-ai-factory/run-ai/control-plane/identity-manager/pkg/config"
	orgconfig "github.com/dsx-ai-factory/run-ai/control-plane/org-unit-service/pkg/config"
	policyconfig "github.com/dsx-ai-factory/run-ai/control-plane/policy-service/pkg/config"
	legacyconfig "github.com/dsx-ai-factory/run-ai/control-plane/temp-backend-settings/pkg/config"
	legacymigrations "github.com/dsx-ai-factory/run-ai/control-plane/temp-backend-settings/pkg/database/migrations"
	legacystartup "github.com/dsx-ai-factory/run-ai/control-plane/temp-backend-settings/pkg/startup"
	tenantconfig "github.com/dsx-ai-factory/run-ai/control-plane/tenants-manager/pkg/config"
	managerconfig "github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/config"
	managermigrations "github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/database/migrations"
	managerrouter "github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/router"
	managerstartup "github.com/dsx-ai-factory/run-ai/control-plane/workloads-manager/pkg/startup"
	workloadconfig "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/config"
	"github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/go_migrations"
	workloadmigrations "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/database/migrations"
	workloadrouter "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/router"
	workloadstartup "github.com/dsx-ai-factory/run-ai/control-plane/workloads/pkg/startup"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/cache/v2"
	globalconfig "github.com/dsx-ai-factory/run-ai/runai-common-packages/config"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/logging"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/metrics"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaidb"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/runaipubsub"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/setting"
	settingdb "github.com/dsx-ai-factory/run-ai/runai-common-packages/setting/database"
	"github.com/dsx-ai-factory/run-ai/runai-common-packages/tracing"
	"github.com/go-chi/chi/v5"
	"golang.org/x/sync/errgroup"
)

type serviceRuntime struct {
	db       *runaidb.Instance
	settings *setting.Instance
}

func (r serviceRuntime) context(ctx context.Context) context.Context {
	return setting.WithInstance(runaidb.WithInstance(ctx, r.db), r.settings)
}

func newServiceRuntime(db *runaidb.Instance, backend setting.BackendClient) serviceRuntime {
	dal := settingdb.NewSettingDALForDB(runaidb.DBForContext(runaidb.WithInstance(context.Background(), db)))
	return serviceRuntime{db: db, settings: setting.NewInstance(dal, backend)}
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "node-health" {
		os.Exit(runNodeHealth(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
	}
	logging.Init(nil)
	logging.Infof("FIPS 140-3 status: enabled=%t enforced=%t version=%q",
		fips140.Enabled(), fips140.Enforced(), fips140.Version())
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := execute(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func execute(ctx context.Context, args []string) error {
	switch {
	case len(args) == 0:
		return run(ctx)
	case len(args) == 1 && args[0] == "agent":
		return runAgentCommand(ctx)
	case len(args) == 1 && args[0] == "anyworkload-controller":
		run, err := configureAnyWorkload("")
		if err != nil {
			return err
		}
		return run(ctx)
	default:
		return errors.New("usage: runai [agent|anyworkload-controller|node-health]")
	}
}

func run(ctx context.Context) (runErr error) {
	if os.Getenv("RUNAI_ADVICE_MODE") != "" && os.Getenv("RUNAI_DROMOS_CERT_DIR") == "" {
		return errors.New("RUNAI_ADVICE_MODE requires RUNAI_DROMOS_CERT_DIR")
	}
	if os.Getenv("RUNAI_EMBED_KARTA") == "true" && os.Getenv("RUNAI_DROMOS_CERT_DIR") == "" {
		return errors.New("RUNAI_EMBED_KARTA requires RUNAI_DROMOS_CERT_DIR")
	}
	cleanup, err := setDefaultEnvironment()
	if err != nil {
		return err
	}
	defer cleanup()
	logging.Init(nil)
	if _, err := metrics.Init(nil); err != nil {
		return fmt.Errorf("initialize metrics: %w", err)
	}
	if _, err := tracing.Init(nil); err != nil {
		return fmt.Errorf("initialize tracing: %w", err)
	}
	if err := cache.Init(nil); err != nil {
		return fmt.Errorf("initialize cache: %w", err)
	}
	base, err := postgresConfig()
	if err != nil {
		return err
	}
	listener, err := listenLoopback("RUNAI_LISTEN_ADDRESS", "127.0.0.1:8080")
	if err != nil {
		return err
	}
	defer listener.Close()
	address := "http://" + listener.Addr().String()
	identityEnabled := os.Getenv("KEYCLOAK_HOST") != ""
	var entry net.Listener
	browserAddress := address
	if os.Getenv("RUNAI_PUBLIC_LISTEN_ADDRESS") != "" {
		if !identityEnabled {
			return errors.New("RUNAI_PUBLIC_LISTEN_ADDRESS requires KEYCLOAK_HOST")
		}
		entry, err = listenLoopback("RUNAI_PUBLIC_LISTEN_ADDRESS", "")
		if err != nil {
			return err
		}
		defer entry.Close()
		browserAddress = "http://" + entry.Addr().String()
		if os.Getenv("APP_URL") == "" {
			if err := os.Setenv("APP_URL", browserAddress); err != nil {
				return fmt.Errorf("set local app URL: %w", err)
			}
		}
	}
	workloadconfig.Init()
	managerconfig.Init()
	policyconfig.Init()
	legacyconfig.InitConfig()
	clusterconfig.Init("")
	if err := authconfig.Init(); err != nil {
		return fmt.Errorf("initialize authorization configuration: %w", err)
	}
	if err := orgconfig.Init(); err != nil {
		return fmt.Errorf("initialize organization service configuration: %w", err)
	}
	if os.Getenv("TENANT_DOMAIN_TEMPLATE") == "" {
		if err := os.Setenv("TENANT_DOMAIN_TEMPLATE", browserAddress); err != nil {
			return fmt.Errorf("set local tenant domain: %w", err)
		}
	}
	if err := tenantconfig.Init(""); err != nil {
		return fmt.Errorf("initialize tenant configuration: %w", err)
	}
	if err := connectBffClient(address); err != nil {
		return fmt.Errorf("configure browser service client: %w", err)
	}
	if identityEnabled {
		idmconfig.InitConfig()
	}
	if err := connectLocalClients(address, identityEnabled); err != nil {
		return err
	}
	if err := connectK8sObjectsTrackerClients(address); err != nil {
		return fmt.Errorf("configure Kubernetes objects tracker clients: %w", err)
	}
	managerstartup.InitializeClients()
	workloadstartup.InitializeClients()
	authclient.Init(&authclient.Config{Url: address})

	runaidb.SetLogger(logging.Actual())
	workloadDB, err := openServiceDB(base, "workloads", "workloads", workloadmigrations.Up)
	if err != nil {
		return err
	}
	defer func() { runErr = errors.Join(runErr, workloadDB.Close()) }()
	managerDB, err := openServiceDB(base, "workloads-manager", "workloads_manager", managermigrations.Up)
	if err != nil {
		return err
	}
	defer func() { runErr = errors.Join(runErr, managerDB.Close()) }()
	legacyDB, err := openServiceDB(base, "temp-backend-settings", "backend", legacymigrations.Up)
	if err != nil {
		return err
	}
	defer func() { runErr = errors.Join(runErr, legacyDB.Close()) }()
	legacyRouter, legacyService := legacystartup.CreateRouter(globalconfig.Get[*legacyconfig.ServicesConfig](), legacyDB)
	trackerDB, err := openK8sObjectsTrackerDB(base)
	if err != nil {
		return err
	}
	defer func() { runErr = errors.Join(runErr, trackerDB.Close()) }()
	trackerRuntime := serviceRuntime{db: trackerDB}
	legacyBackend := legacySettingsBackend{service: legacyService}
	workloadService := newServiceRuntime(workloadDB, legacyBackend)
	managerService := newServiceRuntime(managerDB, nil)
	if err := go_migrations.MigrateWithContext(workloadService.context(ctx)); err != nil {
		return fmt.Errorf("run workloads Go migrations: %w", err)
	}
	workloadstartup.InitializePresets(workloadService.context(ctx))
	if err := workloadstartup.RegisterSettings(workloadService.context(ctx)); err != nil {
		return fmt.Errorf("register workload settings: %w", err)
	}
	if err := managerstartup.RegisterSettings(managerService.context(ctx)); err != nil {
		return fmt.Errorf("register workload manager settings: %w", err)
	}
	if err := workloadstartup.MigrateSettings(workloadService.context(ctx)); err != nil {
		return err
	}

	orgDB, err := openOrganizationDB(base)
	if err != nil {
		return err
	}
	defer func() { runErr = errors.Join(runErr, orgDB.Close()) }()
	clusterDB, err := openClusterDB(base)
	if err != nil {
		return err
	}
	defer func() { runErr = errors.Join(runErr, clusterDB.Close()) }()
	authDB, err := openAuthorizationDB(base)
	if err != nil {
		return err
	}
	defer func() { runErr = errors.Join(runErr, authDB.Close()) }()
	policyDB, err := openPolicyDB(base)
	if err != nil {
		return err
	}
	defer func() { runErr = errors.Join(runErr, policyDB.Close()) }()
	tenantDB, err := openTenantDB(base)
	if err != nil {
		return err
	}
	defer func() { runErr = errors.Join(runErr, tenantDB.Close()) }()
	bffDB, err := openBffDB(base)
	if err != nil {
		return err
	}
	defer func() { runErr = errors.Join(runErr, bffDB.Close()) }()
	bff, err := newBffService(ctx, newServiceRuntime(bffDB, legacyBackend), serviceRuntime{db: tenantDB})
	if err != nil {
		return err
	}
	var identity identityService
	if identityEnabled {
		idmDB, err := openIdentityDB(base)
		if err != nil {
			return err
		}
		defer func() { runErr = errors.Join(runErr, idmDB.Close()) }()
		identity, err = newIdentityService(ctx, newServiceRuntime(idmDB, nil))
		if err != nil {
			return err
		}
	}
	runaipubsub.SetLogger(logging.Actual())
	if _, err := runaipubsub.InitAsync(nil); err != nil {
		return fmt.Errorf("initialize event bus: %w", err)
	}
	defer func() { runErr = errors.Join(runErr, runaipubsub.Close()) }()
	org, err := newOrganizationService(ctx, newServiceRuntime(orgDB, legacyBackend))
	if err != nil {
		return err
	}
	clusters, err := newClusterService(ctx, newServiceRuntime(clusterDB, legacyBackend))
	if err != nil {
		return err
	}
	auth, err := newAuthorizationService(ctx, newServiceRuntime(authDB, legacyBackend))
	if err != nil {
		return err
	}
	policy := newPolicyService(ctx, serviceRuntime{db: policyDB})
	tenant := newTenantService(serviceRuntime{db: tenantDB})
	registerEvents(workloadService, managerService, org, clusters, auth, policy.runtime, identity, trackerRuntime)

	assets, err := frontendAssets()
	if err != nil {
		return fmt.Errorf("open embedded frontend: %w", err)
	}
	frontend, err := frontendHandler(assets)
	if err != nil {
		return fmt.Errorf("initialize frontend routes: %w", err)
	}
	handler := routes{
		api: []chi.Router{
			workloadrouter.CreateRouterWithRuntime(workloadDB, workloadService.settings),
			managerrouter.CreateRouterWithRuntime(managerDB, managerService.settings),
			legacyRouter,
			org.router,
			clusters.router,
			auth.router,
			policy,
			tenant.router,
			bff,
			workloadrouter.CreateHelperRouter(),
			newK8sObjectsTracker(trackerRuntime),
		},
		frontend: frontend,
	}
	if identity.router != nil {
		handler.api = append(handler.api, identity.router)
	}
	workerCtx, stopWorkers := context.WithCancel(ctx)
	defer stopWorkers()
	workloadstartup.StartHelpers(workloadService.context(workerCtx))
	org.startHelpers(workerCtx)
	clusters.startHelpers(workerCtx)
	auth.startHelpers(workerCtx)
	tenant.startHelpers(workerCtx)
	var agent func(context.Context) error
	if secretFile := os.Getenv("RUNAI_AGENT_SECRET_FILE"); secretFile != "" {
		if entry == nil {
			return errors.New("embedded Agent requires RUNAI_PUBLIC_LISTEN_ADDRESS")
		}
		agent, err = configureAgent(secretFile, browserAddress)
		if err != nil {
			return err
		}
	}
	var anyWorkload func(context.Context) error
	if certDir := os.Getenv("RUNAI_DROMOS_CERT_DIR"); certDir != "" {
		anyWorkload, err = configureAnyWorkload(certDir)
		if err != nil {
			return err
		}
	}

	var statusSync func(context.Context) error
	if os.Getenv("RUNAI_ENABLE_STATUS_SYNC") == "true" {
		if agent == nil {
			return errors.New("RUNAI_ENABLE_STATUS_SYNC requires RUNAI_AGENT_SECRET_FILE")
		}
		statusSync, err = configureStatusSync(browserAddress)
		if err != nil {
			return err
		}
	}

	var public http.Handler
	if entry != nil {
		public, err = newGateway(handler, globalconfig.Get[*idmconfig.Iam]().Url)
		if err != nil {
			return err
		}
	}
	servers, serverCtx := errgroup.WithContext(ctx)
	servers.Go(func() error { return serve(serverCtx, listener, localRequest(handler)) })
	if entry != nil {
		servers.Go(func() error { return serve(serverCtx, entry, localRequest(public)) })
	}
	if agent != nil {
		servers.Go(func() error { return agent(serverCtx) })
	}
	if anyWorkload != nil {
		servers.Go(func() error { return anyWorkload(serverCtx) })
	}
	if statusSync != nil {
		servers.Go(func() error { return statusSync(serverCtx) })
	}
	return servers.Wait()
}

func setDefaultEnvironment() (func(), error) {
	if os.Getenv("SERVICE_NAME") == "" {
		if err := os.Setenv("SERVICE_NAME", "runai-workloads"); err != nil {
			return nil, fmt.Errorf("set runtime service name: %w", err)
		}
	}
	if os.Getenv("SECRETS_MOUNT_PATH") != "" {
		return func() {}, nil
	}
	if _, err := os.Stat("/etc/secrets"); !errors.Is(err, os.ErrNotExist) {
		return func() {}, err
	}
	directory, err := os.MkdirTemp("", "runai-secrets-*")
	if err != nil {
		return nil, fmt.Errorf("prepare local secrets directory: %w", err)
	}
	cleanup := func() {
		if err := os.Remove(directory); err != nil {
			logging.Warnf("remove temporary secrets directory: %v", err)
		}
	}
	if err := os.Setenv("SECRETS_MOUNT_PATH", directory); err != nil {
		cleanup()
		return nil, fmt.Errorf("set local secrets directory: %w", err)
	}
	return cleanup, nil
}

func listenLoopback(setting, defaultAddress string) (net.Listener, error) {
	address := os.Getenv(setting)
	if address == "" {
		address = defaultAddress
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		return nil, fmt.Errorf("%s must use a loopback IP address", setting)
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w", address, err)
	}
	return listener, nil
}

func connectLocalClients(address string, identityEnabled bool) error {
	w := *globalconfig.Get[*workloadconfig.ServicesConfig]()
	m := *globalconfig.Get[*managerconfig.Services]()
	legacy := *globalconfig.Get[*legacyconfig.ServicesConfig]()
	org := *globalconfig.Get[*orgconfig.Server]()
	clusters := *globalconfig.Get[*clusterconfig.App]()
	clusterBackend := *globalconfig.Get[*clusterconfig.Backend]()
	auth := *globalconfig.Get[*authconfig.Server]()
	policy := *globalconfig.Get[*policyconfig.ServicesConfig]()
	w.WorkloadsManagerServiceUrl = address
	w.TempBackendSettingsUrl = address
	w.OrgUnitUrl = address
	w.ClusterServiceUrl = address
	w.PolicyServiceUrl = address
	w.TenantsManagerUrl = address
	m.WorkloadsUrl = address
	m.OrgUnitUrl = address
	m.ClusterServiceUrl = address
	m.AuthorizationUrl = address
	m.PolicyServiceUrl = address
	legacy.WorkloadsServiceURL = address
	legacy.OrgUnitServiceURL = address
	legacy.ClusterServiceURL = address
	legacy.AuthorizationServiceURL = address
	legacy.TenantManagerURL = address
	org.WorkloadsServiceUrl = address
	org.TempBackendSettingsUrl = address
	org.ClustersServiceUrl = address
	org.TenantsManagerUrl = address
	clusters.OrgUnitServiceUrl = address
	clusters.WorkloadsServiceUrl = address
	clusters.TenantsManagerServiceUrl = address
	clusterBackend.TempBackendSettingsUrl = address
	auth.TempBackendSettingsUrl = address
	auth.ClusterServiceUrl = address
	auth.OrgUnitServiceUrl = address
	auth.TenantServiceUrl = address
	policy.ClusterServiceUrl = address
	policy.OrgUnitServiceUrl = address
	if identityEnabled {
		if err := connectIdentityClients(address); err != nil {
			return err
		}
		legacy.IdentityManagerURL = address
	}
	if err := globalconfig.Set(&w); err != nil {
		return fmt.Errorf("configure workloads client: %w", err)
	}
	if err := globalconfig.Set(&m); err != nil {
		return fmt.Errorf("configure workload manager client: %w", err)
	}
	if err := globalconfig.Set(&legacy); err != nil {
		return fmt.Errorf("configure tenant settings client: %w", err)
	}
	if err := globalconfig.Set(&org); err != nil {
		return fmt.Errorf("configure organization service: %w", err)
	}
	if err := globalconfig.Set(&clusters); err != nil {
		return fmt.Errorf("configure cluster service: %w", err)
	}
	if err := globalconfig.Set(&clusterBackend); err != nil {
		return fmt.Errorf("configure cluster service settings client: %w", err)
	}
	if err := globalconfig.Set(&auth); err != nil {
		return fmt.Errorf("configure authorization service: %w", err)
	}
	if err := globalconfig.Set(&policy); err != nil {
		return fmt.Errorf("configure policy service: %w", err)
	}
	return nil
}

type routes struct {
	api      []chi.Router
	frontend http.Handler
}

func (r routes) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	if r.frontend != nil && request.URL.Path == "/" && acceptsHTML(request) {
		r.frontend.ServeHTTP(w, request)
		return
	}
	for _, router := range r.api {
		if router.Match(chi.NewRouteContext(), request.Method, request.URL.Path) {
			router.ServeHTTP(w, request)
			return
		}
	}
	if r.frontend != nil {
		r.frontend.ServeHTTP(w, request)
		return
	}
	http.NotFound(w, request)
}

func localRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		host, _, err := net.SplitHostPort(request.Host)
		if err != nil {
			host = strings.Trim(request.Host, "[]")
		}
		if !net.ParseIP(host).IsLoopback() && !strings.EqualFold(host, "localhost") {
			http.Error(w, "local host required", http.StatusForbidden)
			return
		}
		if origin := request.Header.Get("Origin"); origin != "" && origin != "http://"+request.Host {
			http.Error(w, "same origin required", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, request)
	})
}

func serve(ctx context.Context, listener net.Listener, handler http.Handler) error {
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	finished := make(chan error, 1)
	go func() { finished <- server.Serve(listener) }()
	logging.Infof("Run:ai combined control-plane services listening at http://%s", listener.Addr())
	select {
	case err := <-finished:
		return err
	case <-ctx.Done():
		stopCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return server.Shutdown(stopCtx)
	}
}
