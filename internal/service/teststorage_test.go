package service

import (
	"context"
	"github.com/alermi/footfall-backend/internal/config"
	"github.com/alermi/footfall-backend/internal/constants"
	"github.com/alermi/footfall-backend/internal/storage"
	"github.com/alermi/footfall-backend/internal/testutils"
	"testing"

	"github.com/google/uuid"
)

// testStorage holds the Postgres-backed pieces the service tests need. It is built directly rather
// than through storage.BootstrapStorageLayerFromEnv, which also constructs SecretsStorage and would
// drag Infisical into the very tests the secretsFolderStore seam exists to keep it out of.
type testStorage struct {
	baseStore                  *storage.BaseStore
	tenantManagementStore      *storage.TenantManagementStore
	tenantManagementRepository *storage.TenantManagementRepository
	schemaManager              *storage.SchemaManager
	tenantStore                *storage.TenantStore
}

func newTestStorage(t *testing.T) testStorage {
	t.Helper()
	baseDB := testutils.NewTestBaseDB(t)
	appConfig := config.LoadAppConfig()

	baseStore, err := storage.NewBaseStore(baseDB)
	if err != nil {
		t.Fatalf("Failed to create the base store: %v", err)
	}
	tenantManagementStore, err := storage.NewTenantManagementStore(baseDB, appConfig.TenantManagementSchemaName)
	if err != nil {
		t.Fatalf("Failed to create the tenant management store: %v", err)
	}
	schemaManager, err := storage.NewSchemaManager(baseDB, appConfig.DevMode)
	if err != nil {
		t.Fatalf("Failed to create the schema manager: %v", err)
	}
	tenantStore, err := storage.NewTenantStore(baseDB)
	if err != nil {
		t.Fatalf("Failed to create the tenant store: %v", err)
	}

	return testStorage{
		baseStore:                  baseStore,
		tenantManagementStore:      tenantManagementStore,
		tenantManagementRepository: &storage.TenantManagementRepository{},
		schemaManager:              schemaManager,
		tenantStore:                tenantStore,
	}
}

func tenantSchemaNames(t *testing.T, tenantID uuid.UUID) (tenantSchemaName string, orphanedSchemaName string) {
	t.Helper()
	tenantSchemaName, err := storage.GetSchemaNameFromTenantID(tenantID)
	if err != nil {
		t.Fatalf("Failed to derive the tenant schema name: %v", err)
	}
	return tenantSchemaName, constants.ORPHANED_TENANT_SCHEMA_PREFIX + tenantSchemaName
}

func createTestSchema(t *testing.T, ctx context.Context, testStore testStorage, schemaName string) {
	t.Helper()
	if err := testStore.baseStore.WithTx(ctx, func(tx storage.BaseTx) error {
		return testStore.schemaManager.CreateSchemaWithExecutor(tx.Gorm(), schemaName)
	}); err != nil {
		t.Fatalf("Failed to create the test schema %q: %v", schemaName, err)
	}
}

func deleteSchema(t *testing.T, testStore testStorage, schemaName string) {
	t.Helper()
	if err := testStore.schemaManager.DeleteSchema(schemaName); err != nil {
		t.Errorf("Failed to clean up the schema %q: %v", schemaName, err)
	}
}
