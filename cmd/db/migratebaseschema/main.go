package main

import (
	"context"
	"go-listen/internal/config"
	"go-listen/internal/constants"
	"go-listen/internal/storage"
	"log/slog"
	"os"
)

// TODO: Probably don't use auto migrate for this. Use manual migrations.
// TODO: Test running this on production with actual field changes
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
	slog.Info("Starting to migrate base schema...")
	err = tenantManager.Tenants.MigrateTenantManagementSchema()
	if err != nil {
		slog.Error("Error on migrate base schema", "error", err)
		os.Exit(1)
	}
	slog.Info("Base schema migrated successfully")
}
