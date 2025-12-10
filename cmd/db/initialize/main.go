package main

import (
	"context"
	"go-listen/internal/config"
	"go-listen/internal/constants"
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

	tenantManager, err := storage.NewTenantManager(context.Background(), constants.BASE_SCHEMA_NAME, dbConfig, infisicalConfig, false)
	if err != nil {
		slog.Error("Error on tenant manager initialization", "error", err)
		os.Exit(1)
	}

	exists, err := tenantManager.SchemaManager.CheckSchemaExists(constants.BASE_SCHEMA_NAME)
	if err != nil {
		slog.Error("Error on check schema exists", "error", err)
		os.Exit(1)
	}

	if exists {
		slog.Error("Base schema already exists")
		os.Exit(1)
	}

	err = tenantManager.CreateTenantManagementSchema()
	if err != nil {
		slog.Error("Error on create base schema", "error", err)
		os.Exit(1)
	}
	slog.Info("Base schema created successfully")
}
