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

	"github.com/alermi/footfall-backend/internal/auth"
	"github.com/alermi/footfall-backend/internal/cameraproxy"
	"github.com/alermi/footfall-backend/internal/camerastatus"
	"github.com/alermi/footfall-backend/internal/config"
	"github.com/alermi/footfall-backend/internal/httpserver"
	"github.com/alermi/footfall-backend/internal/scheduler"
	"github.com/alermi/footfall-backend/internal/service"
	"github.com/alermi/footfall-backend/internal/storage"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	appConfig := config.LoadAppConfig()

	authConfig, err := config.LoadAuthConfig()
	if err != nil {
		slog.Error("Failed to load auth config", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	authServiceConfig := auth.ServiceConfig{
		SystemAdminOrganizationID: authConfig.SystemAdminOrganizationID,
		ClerkSecretKey:            authConfig.ClerkSecretKey,
		InviteRedirectURL:         authConfig.InviteRedirectURL,
	}

	authService, err := auth.NewClerkService(authServiceConfig)
	if err != nil {
		slog.Error("Error initializing auth service", "error", err)
		os.Exit(1)
	}

	infisicalConfig, err := config.LoadInfisicalConfig()
	if err != nil {
		slog.Error("Failed to load infisical config", "error", err)
		os.Exit(1)
	}

	dbConfig, err := config.LoadDatabaseConfig()
	if err != nil {
		slog.Error("Failed to load database config", "error", err)
		os.Exit(1)
	}

	storageLayer, err := storage.Bootstrap(ctx, storage.Dependencies{
		DBConfig:                   dbConfig,
		AppConfig:                  appConfig,
		InfisicalConfig:            infisicalConfig,
		TenantManagementSchemaName: appConfig.TenantManagementSchemaName,
	})
	if err != nil {
		slog.Error("Error on bootstrap storage", "error", err)
		os.Exit(1)
	}
	defer storageLayer.Close()

	cameraProxy := &cameraproxy.CameraSubprocessProxy{}

	serviceLayer, err := service.Bootstrap(ctx, service.Dependencies{
		AuthService:                authService,
		TenantManagementRepository: storageLayer.TenantManagementRepository,
		TenantManagementStore:      storageLayer.TenantManagementStore,
		SecretsStorage:             storageLayer.SecretsStorage,
		SchemaManager:              storageLayer.SchemaManager,
		TenantRepository:           storageLayer.TenantRepository,
		TenantStore:                storageLayer.TenantStore,
		BaseStore:                  storageLayer.BaseStore,
		ActivityFetcher:            cameraProxy,
		CameraStatusMapProvider:    camerastatus.NewMap,
	})
	if err != nil {
		slog.Error("Error on bootstrap service", "error", err)
		os.Exit(1)
	}

	allTenants, err := serviceLayer.TenantManagementService.Tenants(ctx)
	if err != nil {
		slog.Error("Error while retrieving tenants on initialization", "error", err)
		os.Exit(1)
	}
	for _, tenant := range allTenants {
		tenantService, err := serviceLayer.TenantServiceFactory.ForTenant(tenant.ID)
		if err != nil {
			slog.Error("Error while getting tenant service at initialization", "error", err)
			os.Exit(1)
		}
		if err = tenantService.Initialize(ctx); err != nil {
			slog.Error("Error while initializing tenant service", "error", err)
			os.Exit(1)
		}
	}

	go scheduler.StartDataFetchSchedule(ctx, serviceLayer.TenantManagementService, serviceLayer.TenantServiceFactory)

	mux := httpserver.NewServer(
		authService,
		serviceLayer.TenantManagementService,
		serviceLayer.TenantServiceFactory,
		serviceLayer.CameraActivityServiceFactory,
		appConfig.AllowedOrigins,
	)
	srv := &http.Server{
		Addr:              ":3001",
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	slog.Info("Listening on port 3001")
	go func() {
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			slog.Error("Error on server listen", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	slog.Info("Shutting down server")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("Error on server shutdown", "error", err)
	}
}

// TODO: Move main's body into a run(ctx, ...) error function, as in
// https://grafana.com/blog/2024/02/09/how-i-write-http-services-in-go-after-13-years/, so tests can start the whole server.
