package main

import (
	"context"
	"go-listen/internal/camerastatus"
	"go-listen/internal/config"
	"go-listen/internal/constants"
	"go-listen/internal/service"
	"go-listen/internal/storage"
	"log/slog"
	"os"
)

func main() {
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

	appConfig, err := config.LoadAppConfig()
	if err != nil {
		slog.Error("Failed to load app config", "error", err)
		os.Exit(1)
	}
	ctx := context.Background()
	storageLayer, err := storage.BootstrapStorageLayer(ctx, storage.StorageDependencies{
		DBConfig:                   dbConfig,
		AppConfig:                  appConfig,
		InfisicalConfig:            infisicalConfig,
		TenantManagementSchemaName: constants.BASE_SCHEMA_NAME,
	})
	if err != nil {
		slog.Error("Error on bootstrap storage", "error", err)
		os.Exit(1)
	}
	defer storageLayer.Close()
	serviceLayer, err := service.BootstrapServiceLayer(ctx, service.ServiceDependencies{
		AuthService:                nil,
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

	exists, err := storageLayer.SchemaManager.CheckSchemaExists(constants.BASE_SCHEMA_NAME)
	if err != nil {
		slog.Error("Error on check schema exists", "error", err)
		os.Exit(1)
	}

	if exists {
		slog.Error("Base schema already exists")
		os.Exit(1)
	}

	err = serviceLayer.TenantManagementService.CreateTenantManagementSchema(ctx)
	if err != nil {
		slog.Error("Error on create base schema", "error", err)
		os.Exit(1)
	}
	slog.Info("Base schema created successfully")
}
