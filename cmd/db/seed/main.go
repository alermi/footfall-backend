package main

import (
	"go-listen/internal/constants"
	"go-listen/internal/devutils"
	"go-listen/internal/storage"
	"os"
)

// TODO: Make sure this never runs on production
// This is only for testing purposes
func main() {
	infisicalUrl, _ := os.LookupEnv("INFISICAL_URL")
	machineClientId, _ := os.LookupEnv("INFISICAL_MACHINE_CLIENT_ID")
	machineClientSecret, _ := os.LookupEnv("INFISICAL_MACHINE_CLIENT_SECRET")
	infisicalEnvironment, _ := os.LookupEnv("INFISICAL_ENVIRONMENT")
	infisicalProjectId, _ := os.LookupEnv("INFISICAL_PROJECT_ID")
	dsn, _ := os.LookupEnv("GORM_DSN")
	storage, err := storage.NewStorage(constants.BASE_SCHEMA_NAME, dsn, infisicalUrl, machineClientId, machineClientSecret, infisicalEnvironment, infisicalProjectId)
	if err != nil {
		panic(err)
	}
	devutils.SeedTenants(storage, storage.SecretsStorage)
}
