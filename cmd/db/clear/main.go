package main

import (
	"context"
	"github.com/alermi/footfall-backend/internal/camerastatus"
	"github.com/alermi/footfall-backend/internal/config"
	"github.com/alermi/footfall-backend/internal/devutils"
	"github.com/alermi/footfall-backend/internal/service"
	"github.com/alermi/footfall-backend/internal/storage"
	"log/slog"
	"os"
)

func main() {
	slog.Info("Clearing database...")
	//TODO: Make other dangerous code paths to check for this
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

	storageLayer, err := storage.BootstrapStorageLayer(context.Background(), storage.StorageDependencies{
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

	serviceLayer, err := service.BootstrapServiceLayer(context.Background(), service.ServiceDependencies{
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

	err = devutils.RemoveAllTenantSecretFolders(storageLayer.SecretsStorage)
	if err != nil {
		slog.Error("Error on remove all tenant secret folders", "error", err)
		os.Exit(1)
	}
	err = devutils.RemoveAllTenantSchemas(serviceLayer.TenantManagementService, storageLayer.SchemaManager)
	if err != nil {
		slog.Error("Error on remove all tenant schemas", "error", err)
		os.Exit(1)
	}
	err = devutils.RemoveTenantManagementSchema(storageLayer.SchemaManager, storageLayer.TenantManagementStore)
	if err != nil {
		slog.Error("Error on remove tenant management schema", "error", err)
		os.Exit(1)
	}
	slog.Info("Database cleared")
}
