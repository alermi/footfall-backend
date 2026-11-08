package service

import (
	"context"
	"errors"
	"fmt"
	"github.com/alermi/footfall-backend/internal/auth"
	"github.com/alermi/footfall-backend/internal/config"
	"github.com/alermi/footfall-backend/internal/constants"
	"github.com/alermi/footfall-backend/internal/migrator"
	"github.com/alermi/footfall-backend/internal/models"
	"github.com/alermi/footfall-backend/internal/storage"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"
)

var _ dbMigrator = (*mockTenantMigrator)(nil)
var _ tenantManagementRepository = (*createTenantFailingRepository)(nil)

// Embeds the real repository so only CreateTenant has to be stubbed.
type createTenantFailingRepository struct {
	*storage.TenantManagementRepository
	err error
}

func (r *createTenantFailingRepository) CreateTenant(tx storage.TenantManagementTx, tenantID uuid.UUID, tenantName string) (*models.Tenant, error) {
	return nil, r.err
}

type mockTenantMigrator struct {
	MigrateTenantSchemaFunc           func(ctx context.Context, tenantID uuid.UUID) error
	MigrateTenantManagementSchemaFunc func(ctx context.Context, schemaName string) error
}

func (m *mockTenantMigrator) MigrateTenantSchema(ctx context.Context, tenantID uuid.UUID) error {
	if m.MigrateTenantSchemaFunc != nil {
		return m.MigrateTenantSchemaFunc(ctx, tenantID)
	}
	return nil
}

// MigrateTenantManagementSchema runs the real migrations unless a test overrides it. These tests
// mock tenant migration to force failures, but they still write tenant rows, so the tenant
// management schema has to actually exist.
func (m *mockTenantMigrator) MigrateTenantManagementSchema(ctx context.Context, schemaName string) error {
	if m.MigrateTenantManagementSchemaFunc != nil {
		return m.MigrateTenantManagementSchemaFunc(ctx, schemaName)
	}
	return (&migrator.DBMigrator{}).MigrateTenantManagementSchema(ctx, schemaName)
}

var _ secretsFolderStore = (*mockSecretsFolderStore)(nil)

// mockSecretsFolderStore records folder lifecycle so a test can assert that a folder was created
// and then deleted again, which a purely function-based mock cannot express.
type mockSecretsFolderStore struct {
	mu           sync.Mutex
	folders      map[uuid.UUID]bool
	createdCount int
	deletedCount int

	CreateTenantFolderFunc func(tenantID uuid.UUID) error
	DeleteTenantFolderFunc func(tenantID uuid.UUID) error
}

func newMockSecretsFolderStore() *mockSecretsFolderStore {
	return &mockSecretsFolderStore{folders: map[uuid.UUID]bool{}}
}

func (m *mockSecretsFolderStore) CreateTenantFolder(tenantID uuid.UUID) error {
	if m.CreateTenantFolderFunc != nil {
		return m.CreateTenantFolderFunc(tenantID)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.folders[tenantID] = true
	m.createdCount++
	return nil
}

func (m *mockSecretsFolderStore) DeleteTenantFolder(tenantID uuid.UUID) error {
	if m.DeleteTenantFolderFunc != nil {
		return m.DeleteTenantFolderFunc(tenantID)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.folders, tenantID)
	m.deletedCount++
	return nil
}

func (m *mockSecretsFolderStore) hasFolder(tenantID uuid.UUID) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.folders[tenantID]
}

func (m *mockSecretsFolderStore) counts() (created int, deleted int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.createdCount, m.deletedCount
}

// testStorage holds the Postgres-backed pieces the tenant management service needs. It is built
// directly rather than through storage.BootstrapStorageLayerFromEnv, which also constructs
// SecretsStorage and would drag Infisical into the very tests the secretsFolderStore seam exists to
// keep it out of.
type testStorage struct {
	baseStore                  *storage.BaseStore
	tenantManagementStore      *storage.TenantManagementStore
	tenantManagementRepository *storage.TenantManagementRepository
	schemaManager              *storage.SchemaManager
}

func newTestStorage(t *testing.T) testStorage {
	t.Helper()
	dbConfig, err := config.LoadDatabaseConfig()
	if err != nil {
		t.Fatalf("Failed to load the database config: %v", err)
	}
	appConfig := config.LoadAppConfig()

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

	baseDB := storage.BaseDB{DB: db}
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

	return testStorage{
		baseStore:                  baseStore,
		tenantManagementStore:      tenantManagementStore,
		tenantManagementRepository: &storage.TenantManagementRepository{},
		schemaManager:              schemaManager,
	}
}

// newTestTenantManagementService wires a service over a real Postgres.
func newTestTenantManagementService(t *testing.T, migrator dbMigrator, folders secretsFolderStore) (*TenantManagementService, testStorage) {
	t.Helper()
	ctx := t.Context()
	testStore := newTestStorage(t)

	tenantManagementService := NewTenantManagementService(
		testStore.tenantManagementRepository,
		testStore.tenantManagementStore,
		folders,
		testStore.schemaManager,
		migrator,
		testStore.baseStore,
		auth.NewMockAuthService(),
	)

	managementSchemaName := testStore.tenantManagementStore.GetTenantManagementSchemaName()
	managementSchemaExists, err := testStore.schemaManager.CheckSchemaExists(managementSchemaName)
	if err != nil {
		t.Fatalf("Failed to check tenant management schema existence: %v", err)
	}
	// Only tear down what we created: a developer database may already hold this schema.
	if !managementSchemaExists {
		if err := tenantManagementService.MigrateTenantManagementSchema(ctx); err != nil {
			t.Fatalf("Failed to create tenant management schema: %v", err)
		}
		t.Cleanup(func() { deleteSchema(t, testStore, managementSchemaName) })
	}

	return tenantManagementService, testStore
}

func deleteSchema(t *testing.T, testStore testStorage, schemaName string) {
	t.Helper()
	if err := testStore.schemaManager.DeleteSchema(schemaName); err != nil {
		t.Errorf("Failed to clean up the schema %q: %v", schemaName, err)
	}
}

func deleteTenantRow(t *testing.T, testStore testStorage, tenantID uuid.UUID) {
	t.Helper()
	// t.Context() is already cancelled by the time cleanups run.
	if err := testStore.tenantManagementStore.WithTenantManagementTx(context.Background(), func(tx storage.TenantManagementTx) error {
		return testStore.tenantManagementRepository.DeleteTenant(tx, tenantID)
	}); err != nil {
		t.Errorf("Failed to clean up the tenant row %v: %v", tenantID, err)
	}
}

func createTestSchema(t *testing.T, ctx context.Context, testStore testStorage, schemaName string) {
	t.Helper()
	if err := testStore.baseStore.WithTx(ctx, func(tx storage.BaseTx) error {
		return testStore.schemaManager.CreateSchemaWithExecutor(tx.Gorm(), schemaName)
	}); err != nil {
		t.Fatalf("Failed to create the test schema %q: %v", schemaName, err)
	}
}

func schemaExists(t *testing.T, testStore testStorage, schemaName string) bool {
	t.Helper()
	exists, err := testStore.schemaManager.CheckSchemaExists(schemaName)
	if err != nil {
		t.Fatalf("Failed to check the existence of schema %q: %v", schemaName, err)
	}
	return exists
}

func assertSchemaExists(t *testing.T, testStore testStorage, schemaName string) {
	t.Helper()
	if !schemaExists(t, testStore, schemaName) {
		t.Errorf("Expected schema %q to exist", schemaName)
	}
}

func assertSchemaNotExists(t *testing.T, testStore testStorage, schemaName string) {
	t.Helper()
	if schemaExists(t, testStore, schemaName) {
		t.Errorf("Expected schema %q not to exist", schemaName)
	}
}

func tenantRowExists(t *testing.T, ctx context.Context, testStore testStorage, tenantID uuid.UUID) bool {
	t.Helper()
	var exists bool
	if err := testStore.tenantManagementStore.WithTenantManagementTx(ctx, func(tx storage.TenantManagementTx) error {
		var err error
		exists, err = testStore.tenantManagementRepository.CheckIfTenantExists(tx, tenantID)
		return err
	}); err != nil {
		t.Fatalf("Failed to check the existence of tenant row %v: %v", tenantID, err)
	}
	return exists
}

func assertTenantRowExists(t *testing.T, ctx context.Context, testStore testStorage, tenantID uuid.UUID) {
	t.Helper()
	if !tenantRowExists(t, ctx, testStore, tenantID) {
		t.Errorf("Expected tenant row %v to exist", tenantID)
	}
}

func assertTenantRowNotExists(t *testing.T, ctx context.Context, testStore testStorage, tenantID uuid.UUID) {
	t.Helper()
	if tenantRowExists(t, ctx, testStore, tenantID) {
		t.Errorf("Expected tenant row %v not to exist", tenantID)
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

func TestCreateTenantRejectsEmptyName(t *testing.T) {
	ctx := t.Context()
	migratedTenantID := uuid.Nil
	migrator := &mockTenantMigrator{
		MigrateTenantSchemaFunc: func(ctx context.Context, tenantID uuid.UUID) error {
			migratedTenantID = tenantID
			return nil
		},
	}
	folderStore := newMockSecretsFolderStore()
	tenantManagementService, _ := newTestTenantManagementService(t, migrator, folderStore)

	tenant, err := tenantManagementService.CreateTenant(ctx, "")
	if err == nil {
		t.Fatal("Expected creating a tenant with an empty name to fail")
	}
	if tenant != nil {
		t.Errorf("Expected no tenant to be returned, got: %v", tenant)
	}
	if migratedTenantID != uuid.Nil {
		t.Error("Expected the name to be rejected before any schema work started")
	}
	if created, _ := folderStore.counts(); created != 0 {
		t.Errorf("Expected no secrets folder to be created, got %d", created)
	}
}

// TestCreateTenantOrphansSchemaWhenInitialMigrationFails covers create-from-scratch: goose Up on a
// brand-new empty schema. A failed upgrade of a live tenant is a different path and does not orphan.
func TestCreateTenantOrphansSchemaWhenInitialMigrationFails(t *testing.T) {
	ctx := t.Context()
	migrationErr := errors.New("simulated tenant migration failure")
	var migratedTenantID uuid.UUID
	migrator := &mockTenantMigrator{
		MigrateTenantSchemaFunc: func(ctx context.Context, tenantID uuid.UUID) error {
			migratedTenantID = tenantID
			return migrationErr
		},
	}
	folderStore := newMockSecretsFolderStore()
	tenantManagementService, testStore := newTestTenantManagementService(t, migrator, folderStore)

	tenant, err := tenantManagementService.CreateTenant(ctx, fmt.Sprintf("rollback-test-%s", uuid.NewString()))
	if !errors.Is(err, migrationErr) {
		t.Fatalf("Expected the migration failure to be returned, got: %v", err)
	}
	if tenant != nil {
		t.Errorf("Expected no tenant to be returned on failure, got: %v", tenant)
	}
	if migratedTenantID == uuid.Nil {
		t.Fatal("Migration was never attempted, so the rollback cannot be verified")
	}

	tenantSchemaName, orphanedSchemaName := tenantSchemaNames(t, migratedTenantID)
	// DeleteSchema is idempotent, so both names are safe if orphaning moved the schema.
	t.Cleanup(func() { deleteSchema(t, testStore, tenantSchemaName) })
	t.Cleanup(func() { deleteSchema(t, testStore, orphanedSchemaName) })

	assertSchemaNotExists(t, testStore, tenantSchemaName)
	assertSchemaExists(t, testStore, orphanedSchemaName)
	assertTenantRowNotExists(t, ctx, testStore, migratedTenantID)

	// Migration runs before the secrets folder, so failing there must not have created one.
	if created, _ := folderStore.counts(); created != 0 {
		t.Errorf("Expected no secrets folder to be created, got %d", created)
	}
}

// TestCreateTenantCommitsRowOnlyAfterSchemaIsReady pins the invariant the creation order exists for.
// Asserting from inside the migration is the only place the intermediate state is observable.
func TestCreateTenantCommitsRowOnlyAfterSchemaIsReady(t *testing.T) {
	ctx := t.Context()
	migrator := &mockTenantMigrator{}
	folderStore := newMockSecretsFolderStore()
	tenantManagementService, testStore := newTestTenantManagementService(t, migrator, folderStore)

	migrationRan := false
	migrator.MigrateTenantSchemaFunc = func(migrateCtx context.Context, tenantID uuid.UUID) error {
		migrationRan = true
		tenantSchemaName, _ := tenantSchemaNames(t, tenantID)
		assertSchemaExists(t, testStore, tenantSchemaName)
		assertTenantRowNotExists(t, migrateCtx, testStore, tenantID)
		return nil
	}

	tenant, err := tenantManagementService.CreateTenant(ctx, fmt.Sprintf("ordering-test-%s", uuid.NewString()))
	if err != nil {
		t.Fatalf("Failed to create the tenant: %v", err)
	}
	if tenant == nil {
		t.Fatal("Expected a tenant to be returned")
	}
	if !migrationRan {
		t.Fatal("Migration was never attempted, so the ordering was not verified")
	}

	tenantSchemaName, orphanedSchemaName := tenantSchemaNames(t, tenant.ID)
	t.Cleanup(func() { deleteSchema(t, testStore, tenantSchemaName) })
	t.Cleanup(func() { deleteSchema(t, testStore, orphanedSchemaName) })
	t.Cleanup(func() { deleteTenantRow(t, testStore, tenant.ID) })

	assertSchemaExists(t, testStore, tenantSchemaName)
	assertSchemaNotExists(t, testStore, orphanedSchemaName)
	assertTenantRowExists(t, ctx, testStore, tenant.ID)
	if !folderStore.hasFolder(tenant.ID) {
		t.Errorf("Expected a secrets folder for tenant %v", tenant.ID)
	}
}

func TestCreateTenantOrphansSchemaWhenSecretsFolderFails(t *testing.T) {
	ctx := t.Context()
	var migratedTenantID uuid.UUID
	migrator := &mockTenantMigrator{
		MigrateTenantSchemaFunc: func(ctx context.Context, tenantID uuid.UUID) error {
			migratedTenantID = tenantID
			return nil
		},
	}
	folderErr := errors.New("simulated secrets folder failure")
	folderStore := newMockSecretsFolderStore()
	folderStore.CreateTenantFolderFunc = func(tenantID uuid.UUID) error {
		return folderErr
	}
	tenantManagementService, testStore := newTestTenantManagementService(t, migrator, folderStore)

	tenant, err := tenantManagementService.CreateTenant(ctx, fmt.Sprintf("folder-failure-test-%s", uuid.NewString()))
	if !errors.Is(err, folderErr) {
		t.Fatalf("Expected the secrets folder failure to be returned, got: %v", err)
	}
	if tenant != nil {
		t.Errorf("Expected no tenant to be returned on failure, got: %v", tenant)
	}
	if migratedTenantID == uuid.Nil {
		t.Fatal("Migration was never attempted, so the rollback cannot be verified")
	}

	tenantSchemaName, orphanedSchemaName := tenantSchemaNames(t, migratedTenantID)
	// DeleteSchema is idempotent, so both names are safe if orphaning moved the schema.
	t.Cleanup(func() { deleteSchema(t, testStore, tenantSchemaName) })
	t.Cleanup(func() { deleteSchema(t, testStore, orphanedSchemaName) })

	assertSchemaNotExists(t, testStore, tenantSchemaName)
	assertSchemaExists(t, testStore, orphanedSchemaName)
	assertTenantRowNotExists(t, ctx, testStore, migratedTenantID)
}

// TestCreateTenantRollsBackFolderAndSchemaWhenEntryFails covers the only path where two rollbacks
// unwind together. LIFO ordering itself is covered by TestCompensatorWithMultipleSuccessfulRollbacks;
// what this test proves is that both rollbacks were registered and both ran.
func TestCreateTenantRollsBackFolderAndSchemaWhenEntryFails(t *testing.T) {
	ctx := t.Context()
	var migratedTenantID uuid.UUID
	migrator := &mockTenantMigrator{
		MigrateTenantSchemaFunc: func(ctx context.Context, tenantID uuid.UUID) error {
			migratedTenantID = tenantID
			return nil
		},
	}
	folderStore := newMockSecretsFolderStore()
	tenantManagementService, testStore := newTestTenantManagementService(t, migrator, folderStore)

	entryErr := errors.New("simulated tenant entry failure")
	tenantManagementService.tenantManagementRepository = &createTenantFailingRepository{
		TenantManagementRepository: testStore.tenantManagementRepository,
		err:                        entryErr,
	}

	tenant, err := tenantManagementService.CreateTenant(ctx, fmt.Sprintf("entry-failure-test-%s", uuid.NewString()))
	if !errors.Is(err, entryErr) {
		t.Fatalf("Expected the tenant entry failure to be returned, got: %v", err)
	}
	if tenant != nil {
		t.Errorf("Expected no tenant to be returned on failure, got: %v", tenant)
	}
	if migratedTenantID == uuid.Nil {
		t.Fatal("Migration was never attempted, so the rollback cannot be verified")
	}

	tenantSchemaName, orphanedSchemaName := tenantSchemaNames(t, migratedTenantID)
	// DeleteSchema is idempotent, so both names are safe if orphaning moved the schema.
	t.Cleanup(func() { deleteSchema(t, testStore, tenantSchemaName) })
	t.Cleanup(func() { deleteSchema(t, testStore, orphanedSchemaName) })

	created, deleted := folderStore.counts()
	if created != 1 || deleted != 1 {
		t.Errorf("Expected the secrets folder to be created once and deleted once, got created=%d deleted=%d", created, deleted)
	}
	if folderStore.hasFolder(migratedTenantID) {
		t.Errorf("Expected the secrets folder for %v to be rolled back", migratedTenantID)
	}
	assertSchemaNotExists(t, testStore, tenantSchemaName)
	assertSchemaExists(t, testStore, orphanedSchemaName)
	assertTenantRowNotExists(t, ctx, testStore, migratedTenantID)
}

// TestTenantAndOrphanedSchemaListsAreDisjoint guards the prefix filtering. If these lists ever
// overlapped, the fetch scheduler would hand orphaned schemas to the tenant service factory and
// RemoveAllTenantSchemas would try to delete the same schema twice.
func TestTenantAndOrphanedSchemaListsAreDisjoint(t *testing.T) {
	ctx := t.Context()
	tenantManagementService, testStore := newTestTenantManagementService(t, &mockTenantMigrator{}, newMockSecretsFolderStore())

	liveSchemaName := constants.TENANT_SCHEMA_PREFIX + uuid.NewString()
	schemaToOrphan := constants.TENANT_SCHEMA_PREFIX + uuid.NewString()
	orphanedSchemaName := constants.ORPHANED_TENANT_SCHEMA_PREFIX + schemaToOrphan

	t.Cleanup(func() { deleteSchema(t, testStore, liveSchemaName) })
	createTestSchema(t, ctx, testStore, liveSchemaName)
	t.Cleanup(func() { deleteSchema(t, testStore, schemaToOrphan) })
	createTestSchema(t, ctx, testStore, schemaToOrphan)
	t.Cleanup(func() { deleteSchema(t, testStore, orphanedSchemaName) })
	if err := testStore.schemaManager.OrphanSchema(schemaToOrphan); err != nil {
		t.Fatalf("Failed to orphan the schema: %v", err)
	}

	tenantSchemas, err := tenantManagementService.GetAllTenantSchemas()
	if err != nil {
		t.Fatalf("Failed to get all tenant schemas: %v", err)
	}
	orphanedSchemas, err := tenantManagementService.GetAllOrphanedTenantSchemas()
	if err != nil {
		t.Fatalf("Failed to get all orphaned tenant schemas: %v", err)
	}

	if !slices.Contains(tenantSchemas, liveSchemaName) {
		t.Errorf("Expected %q in the tenant schema list", liveSchemaName)
	}
	if slices.Contains(tenantSchemas, orphanedSchemaName) {
		t.Errorf("Did not expect the orphaned schema %q in the tenant schema list", orphanedSchemaName)
	}
	if !slices.Contains(orphanedSchemas, orphanedSchemaName) {
		t.Errorf("Expected %q in the orphaned schema list", orphanedSchemaName)
	}
	if slices.Contains(orphanedSchemas, liveSchemaName) {
		t.Errorf("Did not expect the live schema %q in the orphaned schema list", liveSchemaName)
	}
}
