package main

import (
	"context"
	"go-listen/internal/constants"
	"go-listen/internal/devutils"
	"go-listen/internal/storage"
	"log"
	"os"
)

func main() {
	log.Println("Clearing database...")
	//TODO: Make other dangerous code paths to check for this
	isDevMode, _ := os.LookupEnv("DEV_MODE")
	if isDevMode != "true" {
		log.Println("Not in dev mode. Exiting...")
		return
	}

	infisicalUrl, _ := os.LookupEnv("INFISICAL_URL")
	machineClientId, _ := os.LookupEnv("INFISICAL_MACHINE_CLIENT_ID")
	machineClientSecret, _ := os.LookupEnv("INFISICAL_MACHINE_CLIENT_SECRET")
	infisicalEnvironment, _ := os.LookupEnv("INFISICAL_ENVIRONMENT")
	infisicalProjectId, _ := os.LookupEnv("INFISICAL_PROJECT_ID")
	dsn, _ := os.LookupEnv("GORM_DSN")
	storage, err := storage.NewStorage(context.Background(), constants.BASE_SCHEMA_NAME, dsn, infisicalUrl, machineClientId, machineClientSecret, infisicalEnvironment, infisicalProjectId)
	if err != nil {
		log.Fatalf("Error on storage initialization. Code: %v", err)
	}
	devutils.RemoveBaseSchema(storage, constants.BASE_SCHEMA_NAME)
	devutils.RemoveAllTenantSecretFolders(storage)
	devutils.RemoveAllTenantSchemas(storage)
	log.Println("Database cleared")
}
