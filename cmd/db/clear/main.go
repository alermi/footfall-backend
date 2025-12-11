package main

import (
	"context"
	"go-listen/internal/config"
	"go-listen/internal/constants"
	"go-listen/internal/devutils"
	"go-listen/internal/storage"
	"log/slog"
	"os"
)

func main() {
	slog.Info("Clearing database...")
	//TODO: Make other dangerous code paths to check for this
	appConfig, err := config.LoadAppConfig()
	if err != nil {
		slog.Error("Failed to load app config", "error", err)
		os.Exit(1)
	}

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

	tenantManager, err := storage.NewTenantManager(context.Background(), constants.BASE_SCHEMA_NAME, dbConfig, infisicalConfig, appConfig.DevMode)
	if err != nil {
		slog.Error("error on tenant manager initialization", "error", err)
		os.Exit(1)
	}
	devutils.RemoveBaseSchema(tenantManager)
	devutils.RemoveAllTenantSecretFolders(tenantManager.SecretsStorage)
	devutils.RemoveAllTenantSchemas(tenantManager)
	slog.Info("Database cleared")
}
