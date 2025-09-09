package main

import (
	"context"
	"errors"
	"go-listen/internal/constants"
	"go-listen/internal/storage"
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
		panic(err)
	}

	exists, err := storage.CheckSchemaExists(constants.BASE_SCHEMA_NAME)
	if err != nil {
		panic(err)
	}

	if exists {
		panic(errors.New("base schema already exists"))
	}

	err = storage.CreateBaseSchema()
	if err != nil {
		panic(err)
	}
}
