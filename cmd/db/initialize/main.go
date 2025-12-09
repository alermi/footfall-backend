package main

import (
	"context"
	"go-listen/internal/constants"
	"go-listen/internal/storage"
	"log/slog"
	"os"
)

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
