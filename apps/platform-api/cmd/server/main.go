package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	platformv1alpha1 "example.invalid/kubernetes-tenant-platform/operator/api/v1alpha1"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/activity"
	platformapi "example.invalid/kubernetes-tenant-platform/platform-api/internal/api"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/authz"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/config"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/desiredstate"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/events"
	githubprovider "example.invalid/kubernetes-tenant-platform/platform-api/internal/github"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/tenant"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("Configuration is invalid", "error", err)
		os.Exit(1)
	}
	restConfig, err := kubeConfig(cfg.Kubeconfig)
	if err != nil {
		logger.Error("Kubernetes configuration failed", "error", err)
		os.Exit(1)
	}
	scheme := runtime.NewScheme()
	if err = platformv1alpha1.AddToScheme(scheme); err != nil {
		logger.Error("Tenant scheme registration failed", "error", err)
		os.Exit(1)
	}
	readCache, err := cache.New(restConfig, cache.Options{Scheme: scheme})
	if err != nil {
		logger.Error("Kubernetes cache creation failed", "error", err)
		os.Exit(1)
	}
	cacheCtx, cancelCache := context.WithCancel(context.Background())
	defer cancelCache()
	var eventStore events.Store
	if cfg.EventStoreMode == "postgres" {
		eventStore, err = events.OpenPostgres(cacheCtx, cfg.EventDatabaseURL, cfg.EventDatabaseMaxOpen, cfg.EventDatabaseMaxIdle, cfg.EventDatabaseLifetime, cfg.EventQueryTimeout)
		if err != nil {
			logger.Error("Durable event store initialization failed")
			os.Exit(1)
		}
	} else {
		logger.Warn("In-memory event storage is enabled; durable audit is unavailable after restart")
		eventStore = events.NewMemoryStore()
	}
	defer eventStore.Close()
	observer := events.NewObserver(eventStore, logger, 256)
	informer, err := readCache.GetInformer(cacheCtx, &platformv1alpha1.Tenant{})
	if err != nil {
		logger.Error("Tenant lifecycle informer creation failed", "error", err)
		os.Exit(1)
	}
	if _, err = informer.AddEventHandler(observer.Handler()); err != nil {
		logger.Error("Tenant lifecycle observer registration failed", "error", err)
		os.Exit(1)
	}
	go observer.Run(cacheCtx)
	go func() {
		if e := readCache.Start(cacheCtx); e != nil {
			logger.Error("Kubernetes cache failed", "error", e)
			cancelCache()
		}
	}()
	if !readCache.WaitForCacheSync(cacheCtx) {
		logger.Error("Kubernetes Tenant cache did not synchronize")
		os.Exit(1)
	}
	kubeClient, err := client.New(restConfig, client.Options{Scheme: scheme, Cache: &client.CacheOptions{Reader: readCache}})
	if err != nil {
		logger.Error("Kubernetes client creation failed", "error", err)
		os.Exit(1)
	}
	directReader, err := client.New(restConfig, client.Options{Scheme: scheme})
	if err != nil {
		logger.Error("Direct Kubernetes reader creation failed", "error", err)
		os.Exit(1)
	}
	discovery, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		logger.Error("Kubernetes discovery client creation failed", "error", err)
		os.Exit(1)
	}
	var authenticator authz.Authenticator = authz.DenyAuthenticator{}
	if cfg.AuthMode == "development" {
		logger.Warn("Development authentication is enabled; do not use this mode in production")
		authenticator = authz.DevelopmentAuthenticator{}
	}
	authorizer := authz.StaticAuthorizer{}
	service := tenant.New(kubeClient, authorizer, directReader).WithEventStore(eventStore)
	if cfg.TenantWriteMode == "gitops" {
		var tokens githubprovider.TokenSource = githubprovider.FileTokenSource{Path: cfg.GitHubTokenFile}
		if cfg.AuthMode == "development" && cfg.GitHubDevelopmentToken != "" {
			logger.Warn("Development GitHub token is enabled; use a GitHub App installation token file in production")
			tokens = githubprovider.StaticDevelopmentToken(cfg.GitHubDevelopmentToken)
		}
		provider := githubprovider.New(cfg.GitHubAPIURL, cfg.GitOpsRepositoryOwner, cfg.GitOpsRepositoryName, &http.Client{Timeout: cfg.RequestTimeout}, tokens)
		var writer desiredstate.Writer = desiredstate.NewGitOpsWriter(provider, cfg.GitOpsTenantRoot, cfg.GitOpsDefaultBranch)
		service.WithWriter(writer)
		go events.NewChangeObserver(eventStore, provider, logger, 30*time.Second, 50).Run(cacheCtx)
	} else {
		logger.Warn("Direct Kubernetes Tenant writes are enabled for development")
	}
	ready := func(ctx context.Context) error {
		_, e := discovery.Discovery().RESTClient().Get().AbsPath("/readyz").DoRaw(ctx)
		return e
	}
	activityService := activity.New(eventStore, authorizer)
	handler := platformapi.NewHandler(service, activityService, authenticator, authorizer, ready, cfg.BodyLimit, cfg.RequestTimeout, logger)
	server := &http.Server{Addr: cfg.Address, Handler: handler, ReadHeaderTimeout: 5e9, ReadTimeout: 15e9, WriteTimeout: 15e9, IdleTimeout: 60e9}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		if e := server.Shutdown(shutdownCtx); e != nil {
			logger.Error("HTTP server shutdown failed", "error", e)
		}
	}()
	logger.Info("Platform API started", "address", cfg.Address, "auth_mode", cfg.AuthMode, "tenant_write_mode", cfg.TenantWriteMode, "event_store_mode", cfg.EventStoreMode)
	if err = server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("HTTP server failed", "error", err)
		os.Exit(1)
	}
}
func kubeConfig(path string) (*rest.Config, error) {
	if path != "" {
		return clientcmd.BuildConfigFromFlags("", path)
	}
	c, e := rest.InClusterConfig()
	if e != nil {
		return nil, errors.New("in-cluster configuration failed and PLATFORM_API_KUBECONFIG was not explicitly configured: " + e.Error())
	}
	return c, nil
}
