package main

import (
	"context"
	"go-listen/internal/constants"
	"go-listen/internal/storage"
	"log/slog"
	"os"
)

// TODO: Test running this on production with actual field changes and tenants
// TODO: Probably don't use auto migrate for this. Use manual migrations.
func main() {
	infisicalUrl, _ := os.LookupEnv("INFISICAL_URL")
	machineClientId, _ := os.LookupEnv("INFISICAL_MACHINE_CLIENT_ID")
	machineClientSecret, _ := os.LookupEnv("INFISICAL_MACHINE_CLIENT_SECRET")
	infisicalEnvironment, _ := os.LookupEnv("INFISICAL_ENVIRONMENT")
	infisicalProjectId, _ := os.LookupEnv("INFISICAL_PROJECT_ID")
	dsn, _ := os.LookupEnv("GORM_DSN")
	tenantManager, err := storage.NewTenantManager(context.Background(), constants.BASE_SCHEMA_NAME, dsn, infisicalUrl, machineClientId, machineClientSecret, infisicalEnvironment, infisicalProjectId)
	if err != nil {
		slog.Error("Error on tenant manager initialization", "error", err)
		os.Exit(1)
	}

	tenantManager.ConnectToExistingTenants()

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
