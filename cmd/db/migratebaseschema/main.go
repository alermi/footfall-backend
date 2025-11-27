package main

import (
	"context"
	"go-listen/internal/constants"
	"go-listen/internal/storage"
	"log"
	"os"
)

// TODO: Probably don't use auto migrate for this. Use manual migrations.
// TODO: Test running this on production with actual field changes
func main() {
	infisicalUrl, _ := os.LookupEnv("INFISICAL_URL")
	machineClientId, _ := os.LookupEnv("INFISICAL_MACHINE_CLIENT_ID")
	machineClientSecret, _ := os.LookupEnv("INFISICAL_MACHINE_CLIENT_SECRET")
	infisicalEnvironment, _ := os.LookupEnv("INFISICAL_ENVIRONMENT")
	infisicalProjectId, _ := os.LookupEnv("INFISICAL_PROJECT_ID")
	dsn, _ := os.LookupEnv("GORM_DSN")
	tenantManager, err := storage.NewTenantManager(context.Background(), constants.BASE_SCHEMA_NAME, dsn, infisicalUrl, machineClientId, machineClientSecret, infisicalEnvironment, infisicalProjectId)
	if err != nil {
		log.Fatalf("Error on tenant manager initialization. Code: %v", err)
	}
	log.Println("Starting to migrate base schema...")
	err = tenantManager.Tenants.MigrateTenantManagementSchema()
	if err != nil {
		log.Fatalf("Error on migrate base schema. Code: %v", err)
	}
	log.Println("Base schema migrated successfully")
}
