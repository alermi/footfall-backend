package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/alermi/footfall-backend/internal/config"
	"github.com/alermi/footfall-backend/internal/devutils"
	"github.com/alermi/footfall-backend/internal/storage"
)

func main() {
	slog.Info("Clearing database...")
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

	storageLayer, err := storage.Bootstrap(context.Background(), storage.Dependencies{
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

	err = devutils.ClearAllData(context.Background(), storageLayer)
	if err != nil {
		slog.Error("Error on clear all data", "error", err)
		os.Exit(1)
	}
	slog.Info("Database cleared")
}
