package main

import (
	"context"
	"go-listen/internal/constants"
	"go-listen/internal/storage"
	"log"
	"os"
)

func main() {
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

	exists, err := storage.CheckSchemaExists(constants.BASE_SCHEMA_NAME)
	if err != nil {
		log.Fatalf("Error on check schema exists. Code: %v", err)
	}

	if exists {
		log.Fatalf("Base schema already exists")
	}

	err = storage.CreateBaseSchema()
	if err != nil {
		log.Fatalf("Error on create base schema. Code: %v", err)
	}
	log.Println("Base schema created successfully")
}
