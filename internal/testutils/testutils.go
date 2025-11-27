package testutils

import (
	"context"
	"go-listen/internal/constants"
	"go-listen/internal/devutils"
	"go-listen/internal/storage"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"

	"github.com/google/uuid"
)

var infisicalUrl string = os.Getenv("TEST_INFISICAL_URL")
var machineClientId string = os.Getenv("TEST_INFISICAL_MACHINE_CLIENT_ID")
var machineClientSecret string = os.Getenv("TEST_INFISICAL_MACHINE_CLIENT_SECRET")
var infisicalEnvironment string = os.Getenv("TEST_INFISICAL_ENVIRONMENT")
var infisicalProjectId string = os.Getenv("TEST_INFISICAL_PROJECT_ID")
var dsn string = os.Getenv("TEST_GORM_DSN")

func InitializeTestStorage(ctx context.Context) error {
	log.Println("Initializing test storage...")
	tenantManager, err := NewTestTenantManager(ctx)
	if err != nil {
		return err
	}
	err = tenantManager.CreateTenantManagementSchema()
	if err != nil {
		return err
	}

	log.Println("Starting to migrate base schema...")
	err = tenantManager.Tenants.MigrateTenantManagementSchema()
	if err != nil {
		return err
	}
	log.Println("Base schema migrated successfully")
	log.Println("Test storage initialized successfully")
	return nil
}

func ClearTestStorage(ctx context.Context) error {
	log.Println("Clearing test storage...")
	tenantManager, err := NewTestTenantManager(ctx)
	if err != nil {
		return err
	}

	devutils.RemoveAllTenantSecretFolders(tenantManager.SecretsStorage)
	devutils.RemoveAllTenantSchemas(tenantManager)
	devutils.RemoveBaseSchema(tenantManager)

	log.Println("Test storage cleared successfully")
	return nil
}

func NewTestTenantManager(ctx context.Context) (*storage.TenantManager, error) {
	return storage.NewTenantManager(ctx, constants.TEST_BASE_SCHEMA_NAME, dsn, infisicalUrl, machineClientId, machineClientSecret, infisicalEnvironment, infisicalProjectId)
}

func SendRequestToServer(server *httptest.Server, method, endpoint, body string, tenantID uuid.UUID) (*http.Response, error) {
	req, err := http.NewRequest(method, server.URL+endpoint, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if tenantID != uuid.Nil {
		req.Header.Set(constants.TENANT_ID_HEADER, tenantID.String())
	}
	resp, err := server.Client().Do(req)
	if err != nil {
		return nil, err
	}
	return resp, nil
}
