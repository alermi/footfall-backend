package testutils

import (
	"context"
	"go-listen/internal/auth"
	"go-listen/internal/camerastatus"
	"go-listen/internal/config"
	"go-listen/internal/constants"
	"go-listen/internal/devutils"
	"go-listen/internal/service"
	"go-listen/internal/storage"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func ClearTestStorage(ctx context.Context) error {
	slog.Info("Clearing test storage...")
	testStorageLayer, err := storage.BootstrapStorageLayerFromEnv(ctx)
	if err != nil {
		return err
	}
	defer testStorageLayer.Close()
	testServiceLayer, err := service.BootstrapServiceLayer(ctx, service.ServiceDependencies{
		AuthService:                auth.NewMockAuthService(),
		BaseStore:                  testStorageLayer.BaseStore,
		TenantManagementRepository: testStorageLayer.TenantManagementRepository,
		TenantManagementStore:      testStorageLayer.TenantManagementStore,
		SecretsStorage:             testStorageLayer.SecretsStorage,
		SchemaManager:              testStorageLayer.SchemaManager,
		TenantRepository:           testStorageLayer.TenantRepository,
		TenantStore:                testStorageLayer.TenantStore,
		ActivityFetcher:            nil,
		CameraStatusMapProvider:    camerastatus.NewCameraStatusMap,
	})
	if err != nil {
		return err
	}

	err = devutils.RemoveAllTenantSecretFolders(testStorageLayer.SecretsStorage)
	if err != nil {
		return err
	}
	err = devutils.RemoveAllTenantSchemas(testServiceLayer.TenantManagementService, testStorageLayer.SchemaManager)
	if err != nil {
		return err
	}
	err = devutils.RemoveTenantManagementSchema(testStorageLayer.SchemaManager, testStorageLayer.TenantManagementStore)
	if err != nil {
		return err
	}

	slog.Info("Test storage cleared successfully")
	return nil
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

func SkipIfCameraTwoConfigMissing(t *testing.T, testConfig config.TestConfig) {
	t.Helper()
	if testConfig.P2PId2 == "" || testConfig.Port2 == 0 || testConfig.Username2 == "" || testConfig.Password2 == "" {
		t.Skip("skipping test because camera 2 config is missing")
	}
}
