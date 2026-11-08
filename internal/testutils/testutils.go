package testutils

import (
	"context"
	"fmt"
	"github.com/alermi/footfall-backend/internal/auth"
	"github.com/alermi/footfall-backend/internal/camerastatus"
	"github.com/alermi/footfall-backend/internal/config"
	"github.com/alermi/footfall-backend/internal/constants"
	"github.com/alermi/footfall-backend/internal/devutils"
	"github.com/alermi/footfall-backend/internal/models"
	"github.com/alermi/footfall-backend/internal/service"
	"github.com/alermi/footfall-backend/internal/storage"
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

func SkipIfCameraOneConfigMissing(t *testing.T, testConfig config.TestConfig) {
	t.Helper()
	if !testConfig.HasCameraOne() {
		t.Skip("skipping test because camera 1 config is missing")
	}
}

func SkipIfCameraTwoConfigMissing(t *testing.T, testConfig config.TestConfig) {
	t.Helper()
	if !testConfig.HasCameraTwo() {
		t.Skip("skipping test because camera 2 config is missing")
	}
}

func CreateScratchTenantSchema(ctx context.Context, tenantID uuid.UUID, baseDB storage.BaseDB) (string, error) {
	appConfig := config.LoadAppConfig()

	tenantStore, err := storage.NewTenantStore(baseDB)
	if err != nil {
		return "", fmt.Errorf("failed to create tenant store for creating scratch tenant: %w", err)
	}
	schemaManager, err := storage.NewSchemaManager(baseDB, appConfig.DevMode)
	if err != nil {
		return "", fmt.Errorf("failed to create schema manager for creating scratch tenant: %w", err)
	}
	schemaName, err := storage.GetSchemaNameFromTenantID(tenantID)
	if err != nil {
		return "", fmt.Errorf("failed to get name for scratch tenant: %w", err)
	}
	if err := tenantStore.WithTenantTx(ctx, tenantID, func(tx storage.TenantTx) error {
		if err := schemaManager.CreateSchemaWithExecutor(tx.Gorm(), schemaName); err != nil {
			return fmt.Errorf("failed to create scratch tenant schema: %w", err)
		}

		err := tx.Gorm().AutoMigrate(models.AllTenantModels()...)
		if err != nil {
			return fmt.Errorf("failed to auto migrate scratch tenant: %w", err)
		}
		return nil
	}); err != nil {
		return "", err
	}
	return schemaName, nil
}

func CreateScratchTenantManagementSchema(ctx context.Context, schemaName string, baseDB storage.BaseDB) error {
	appConfig := config.LoadAppConfig()

	schemaManager, err := storage.NewSchemaManager(baseDB, appConfig.DevMode)
	if err != nil {
		return fmt.Errorf("failed to create schema manager for creating scratch tenant management schema: %w", err)
	}
	tenantManagementStore, err := storage.NewTenantManagementStore(baseDB, schemaName)
	if err != nil {
		return fmt.Errorf("failed to create tenant management store for creating scratch tenant management schema: %w", err)
	}
	return tenantManagementStore.WithTenantManagementTx(ctx, func(tx storage.TenantManagementTx) error {
		if err := schemaManager.CreateSchemaWithExecutor(tx.Gorm(), schemaName); err != nil {
			return fmt.Errorf("failed to create scratch tenant management schema: %w", err)
		}

		err := tx.Gorm().AutoMigrate(models.AllTenantManagementModels()...)
		if err != nil {
			return fmt.Errorf("failed to auto migrate scratch tenant management schema: %w", err)
		}
		return nil
	})
}
func AssertSchemaHasTables(t *testing.T, baseDB storage.BaseDB, schemaName string) {
	t.Helper()
	var tables []string
	if err := baseDB.Raw(
		`SELECT table_name FROM information_schema.tables WHERE table_schema = ?`, schemaName,
	).Scan(&tables).Error; err != nil {
		t.Fatalf("Failed to list the tables in %q: %v", schemaName, err)
	}
	if len(tables) == 0 {
		t.Fatalf("Expected AutoMigrate to create tables in %q, found none", schemaName)
	}
	t.Logf("Schema %q contains %d table(s): %v", schemaName, len(tables), tables)
}

// NewTestBaseDB opens a connection through storage.OpenPostgres so tests share production's GORM
// configuration. Anything that runs AutoMigrate depends on this: on a bare gorm.Config the models
// would migrate to pluralised table names and silently disagree with the migrations.
func NewTestBaseDB(t *testing.T) storage.BaseDB {
	t.Helper()
	dbConfig, err := config.LoadDatabaseConfig()
	if err != nil {
		t.Fatalf("Failed to load the database config: %v", err)
	}
	db, err := storage.OpenPostgres(dbConfig.DSN)
	if err != nil {
		t.Fatalf("Failed to open a database connection: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("Failed to get the underlying database connection: %v", err)
	}
	t.Cleanup(func() {
		if err := sqlDB.Close(); err != nil {
			t.Errorf("Failed to close the database connection: %v", err)
		}
	})
	return storage.BaseDB{DB: db}
}
