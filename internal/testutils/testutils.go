package testutils

import (
	"context"
	"go-listen/internal/config"
	"go-listen/internal/constants"
	"go-listen/internal/devutils"
	"go-listen/internal/storage"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/google/uuid"
)

func InitializeTestStorage(ctx context.Context) error {
	slog.Info("Initializing test storage...")
	tenantManager, err := NewTestTenantManager(ctx)
	if err != nil {
		return err
	}
	err = tenantManager.CreateTenantManagementSchema()
	if err != nil {
		return err
	}

	slog.Info("Starting to migrate base schema...")
	err = tenantManager.Tenants.MigrateTenantManagementSchema()
	if err != nil {
		return err
	}
	slog.Info("Base schema migrated successfully")
	slog.Info("Test storage initialized successfully")
	return nil
}

func ClearTestStorage(ctx context.Context) error {
	slog.Info("Clearing test storage...")
	tenantManager, err := NewTestTenantManager(ctx)
	if err != nil {
		return err
	}

	devutils.RemoveAllTenantSecretFolders(tenantManager.SecretsStorage)
	devutils.RemoveAllTenantSchemas(tenantManager)
	devutils.RemoveBaseSchema(tenantManager)

	slog.Info("Test storage cleared successfully")
	return nil
}

func NewTestTenantManager(ctx context.Context) (*storage.TenantManager, error) {
	infisicalConfig, err := config.LoadTestInfisicalConfig()
	if err != nil {
		return nil, err
	}
	dbConfig, err := config.LoadTestDatabaseConfig()
	if err != nil {
		return nil, err
	}

	return storage.NewTenantManager(ctx, constants.TEST_BASE_SCHEMA_NAME, dbConfig, infisicalConfig, true)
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
