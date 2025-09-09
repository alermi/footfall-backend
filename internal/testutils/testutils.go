package testutils

import (
	"context"
	"go-listen/internal/constants"
	"go-listen/internal/devutils"
	"go-listen/internal/storage"
	"log"
	"os"
)

var infisicalUrl string = os.Getenv("TEST_INFISICAL_URL")
var machineClientId string = os.Getenv("TEST_INFISICAL_MACHINE_CLIENT_ID")
var machineClientSecret string = os.Getenv("TEST_INFISICAL_MACHINE_CLIENT_SECRET")
var infisicalEnvironment string = os.Getenv("TEST_INFISICAL_ENVIRONMENT")
var infisicalProjectId string = os.Getenv("TEST_INFISICAL_PROJECT_ID")
var dsn string = os.Getenv("TEST_GORM_DSN")

func InitializeTestStorage(ctx context.Context) error {
	log.Println("Initializing test storage...")
	storage, err := NewTestStorageConnection(ctx)
	if err != nil {
		return err
	}

	devutils.CreateBaseSchema(storage, constants.TEST_BASE_SCHEMA_NAME)
	log.Println("Starting to migrate base schema...")
	err = storage.MigrateBaseSchema()
	if err != nil {
		return err
	}
	log.Println("Base schema migrated successfully")
	log.Println("Test storage initialized successfully")
	return nil
}

func ClearTestStorage(ctx context.Context) error {
	log.Println("Clearing test storage...")
	storage, err := NewTestStorageConnection(ctx)
	if err != nil {
		return err
	}

	devutils.RemoveAllTenantSecretFolders(storage)
	devutils.RemoveAllTenantSchemas(storage)
	devutils.RemoveBaseSchema(storage, constants.TEST_BASE_SCHEMA_NAME)
	log.Println("Test storage cleared successfully")
	return nil
}

func NewTestStorageConnection(ctx context.Context) (*storage.Storage, error) {
	return storage.NewStorage(ctx, constants.TEST_BASE_SCHEMA_NAME, dsn, infisicalUrl, machineClientId, machineClientSecret, infisicalEnvironment, infisicalProjectId)
}
