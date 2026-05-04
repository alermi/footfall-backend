package main

import (
	"context"
	"go-listen/internal/auth"
	"go-listen/internal/cameraproxy"
	"go-listen/internal/camerastatus"
	"go-listen/internal/config"
	"go-listen/internal/httpserver"
	"go-listen/internal/scheduler"
	"go-listen/internal/service"
	"go-listen/internal/storage"
	"log/slog"
	"net/http"
	"os"

	"go-listen/internal/constants"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	appConfig, err := config.LoadAppConfig()
	if err != nil {
		slog.Error("Failed to load app config", "error", err)
		os.Exit(1)
	}

	authConfig, err := config.LoadAuthConfig()
	if err != nil {
		slog.Error("Failed to load auth config", "error", err)
		os.Exit(1)
	}

	ctx := context.Background()
	authServiceConfig := auth.AuthServiceConfig{
		SystemAdminOrganizationID: authConfig.SystemAdminOrganizationID,
		ClerkSecretKey:            authConfig.ClerkSecretKey,
		InviteRedirectURL:         authConfig.InviteRedirectURL,
	}

	authService, err := auth.NewClerkAuthService(authServiceConfig)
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

	tenantManagementSchemaName := constants.BASE_SCHEMA_NAME

	storageLayer, err := storage.BootstrapStorageLayer(ctx, storage.StorageDependencies{
		DBConfig:                   dbConfig,
		AppConfig:                  appConfig,
		InfisicalConfig:            infisicalConfig,
		TenantManagementSchemaName: tenantManagementSchemaName,
	})
	if err != nil {
		slog.Error("Error on bootstrap storage", "error", err)
		os.Exit(1)
	}
	defer storageLayer.Close()

	cameraProxy := &cameraproxy.CameraSubprocessProxy{}

	serviceLayer, err := service.BootstrapServiceLayer(ctx, service.ServiceDependencies{
		AuthService:                authService,
		TenantManagementRepository: storageLayer.TenantManagementRepository,
		TenantManagementStore:      storageLayer.TenantManagementStore,
		SecretsStorage:             storageLayer.SecretsStorage,
		SchemaManager:              storageLayer.SchemaManager,
		TenantRepository:           storageLayer.TenantRepository,
		TenantStore:                storageLayer.TenantStore,
		BaseStore:                  storageLayer.BaseStore,
		ActivityFetcher:            cameraProxy,
		CameraStatusMapProvider:    camerastatus.NewCameraStatusMap,
	})
	if err != nil {
		slog.Error("Error on bootstrap service", "error", err)
		os.Exit(1)
	}

	allTenants, err := serviceLayer.TenantManagementService.GetAllTenants(ctx)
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
	slog.Info("Listening on port 3001")
	err = http.ListenAndServe(":3001", mux)
	if err != nil {
		slog.Error("Error on server listen", "error", err)
		os.Exit(1)
	}
}

//TODO: Continue the implementation of https://grafana.com/blog/2024/02/09/how-i-write-http-services-in-go-after-13-years/
