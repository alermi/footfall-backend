package main

import (
	"context"
	"go-listen/internal/config"
	"go-listen/internal/constants"
	"go-listen/internal/storage"
	"log/slog"
	"os"
)

// TODO: Test running this on production with actual field changes and tenants
// TODO: Probably don't use auto migrate for this. Use manual migrations.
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
		slog.Error("error on tenant manager initialization", "error", err)
		os.Exit(1)
	}

	if err := tenantManager.ConnectToExistingTenants(); err != nil {
		slog.Error("Could not connect to existing tenants", "error", err)
		os.Exit(1)
	}

	tenantConnections := tenantManager.GetAllTenantConnections()
	for _, tenantConnection := range tenantConnections {
		err := tenantConnection.TenantDB.MigrateDB()
		if err != nil {
			slog.Error("Error on migrate DB for tenant", "tenant_id", tenantConnection.TenantId.String(), "error", err)
			os.Exit(1)
		}
		slog.Info("Tenant migrated successfully", "tenant_id", tenantConnection.TenantId.String())
	}
	slog.Info("Tenant schemas migrated successfully")
}
