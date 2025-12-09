package main

import (
	"context"
	"go-listen/internal/constants"
	"go-listen/internal/devutils"
	"go-listen/internal/storage"
	"log/slog"
	"os"
)

func main() {
	slog.Info("Clearing database...")
	//TODO: Make other dangerous code paths to check for this
	isDevMode, _ := os.LookupEnv("DEV_MODE")
	if isDevMode != "true" {
		slog.Warn("Not in dev mode. Exiting...")
		return
	}

	infisicalUrl, _ := os.LookupEnv("INFISICAL_URL")
	machineClientId, _ := os.LookupEnv("INFISICAL_MACHINE_CLIENT_ID")
	machineClientSecret, _ := os.LookupEnv("INFISICAL_MACHINE_CLIENT_SECRET")
	infisicalEnvironment, _ := os.LookupEnv("INFISICAL_ENVIRONMENT")
	infisicalProjectId, _ := os.LookupEnv("INFISICAL_PROJECT_ID")
	dsn, _ := os.LookupEnv("GORM_DSN")
	tenantManager, err := storage.NewTenantManager(context.Background(), constants.BASE_SCHEMA_NAME, dsn, infisicalUrl, machineClientId, machineClientSecret, infisicalEnvironment, infisicalProjectId)
	if err != nil {
		slog.Error("error on tenant manager initialization", "error", err)
		os.Exit(1)
	}
	devutils.RemoveBaseSchema(tenantManager)
	devutils.RemoveAllTenantSecretFolders(tenantManager.SecretsStorage)
	devutils.RemoveAllTenantSchemas(tenantManager)
	slog.Info("Database cleared")
}
