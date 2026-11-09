package main

import (
	"context"
	"github.com/alermi/footfall-backend/internal/auth"
	"github.com/alermi/footfall-backend/internal/camerastatus"
	"github.com/alermi/footfall-backend/internal/config"
	"github.com/alermi/footfall-backend/internal/devutils"
	"github.com/alermi/footfall-backend/internal/service"
	"github.com/alermi/footfall-backend/internal/storage"
	"log/slog"
	"os"
)

// TODO: Make sure this never runs on production
// This is only for testing purposes
func main() {
	slog.Info("Seeding database...")
	appConfig := config.LoadAppConfig()

	if !appConfig.DevMode {
		slog.Warn("Not in dev mode. Exiting...")
		return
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

	seedConfig, err := config.LoadSeedConfig()
	if err != nil {
		slog.Error("Failed to load seed config", "error", err)
		os.Exit(1)
	}

	ctx := context.Background()
	storageLayer, err := storage.BootstrapStorageLayer(ctx, storage.StorageDependencies{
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

	// Initialize Clerk SDK with secret key
	authConfig, err := config.LoadAuthConfig()
	if err != nil {
		slog.Error("Failed to load auth config", "error", err)
		os.Exit(1)
	}
	authService, err := auth.NewClerkAuthService(auth.AuthServiceConfig{
		SystemAdminOrganizationID: authConfig.SystemAdminOrganizationID,
		ClerkSecretKey:            authConfig.ClerkSecretKey,
	})
	if err != nil {
		slog.Error("Failed to initialize auth service", "error", err)
		os.Exit(1)
	}
	slog.Info("Clerk SDK initialized")
	serviceLayer, err := service.BootstrapServiceLayer(ctx, service.ServiceDependencies{
		AuthService:                authService,
		BaseStore:                  storageLayer.BaseStore,
		TenantManagementRepository: storageLayer.TenantManagementRepository,
		TenantManagementStore:      storageLayer.TenantManagementStore,
		SecretsStorage:             storageLayer.SecretsStorage,
		SchemaManager:              storageLayer.SchemaManager,
		TenantRepository:           storageLayer.TenantRepository,
		TenantStore:                storageLayer.TenantStore,
		ActivityFetcher:            nil,
		CameraStatusMapProvider:    camerastatus.NewCameraStatusMap,
	})
	if err != nil {
		slog.Error("Error on bootstrap service", "error", err)
		os.Exit(1)
	}

	if _, err := devutils.SeedTenants(ctx, serviceLayer.TenantManagementService, serviceLayer.TenantServiceFactory, seedConfig); err != nil {
		slog.Error("Error on seed tenants", "error", err)
		os.Exit(1)
	}
}
