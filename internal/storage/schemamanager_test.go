package storage

import (
	"github.com/alermi/footfall-backend/internal/config"
	"github.com/alermi/footfall-backend/internal/constants"
	"testing"

	"github.com/google/uuid"
)

// newTestSchemaManager builds the smallest SchemaManager that can reach Postgres. It deliberately
// avoids BootstrapStorageLayerFromEnv, which also constructs SecretsStorage and would drag Infisical
// into tests that only touch schemas. DevMode comes from DEV_MODE so DeleteSchema cannot run
// against a non-dev database.
func newTestSchemaManager(t *testing.T) *SchemaManager {
	t.Helper()
	appConfig := config.LoadAppConfig()

	return newTestSchemaManagerWithDevMode(t, appConfig.DevMode)
}

func newTestSchemaManagerWithDevMode(t *testing.T, devMode bool) *SchemaManager {
	t.Helper()
	dbConfig, err := config.LoadDatabaseConfig()
	if err != nil {
		t.Fatalf("Failed to load the database config: %v", err)
	}
	db, err := OpenPostgres(dbConfig.DSN)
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
	schemaManager, err := NewSchemaManager(BaseDB{DB: db}, devMode)
	if err != nil {
		t.Fatalf("Failed to create the schema manager: %v", err)
	}
	return schemaManager
}

// newTestTenantSchemaName returns a name shaped like a real tenant schema. The UUID hyphens matter:
// they are why the schema name has to be quoted everywhere it reaches SQL.
func newTestTenantSchemaName() string {
	return constants.TENANT_SCHEMA_PREFIX + uuid.NewString()
}

func deleteSchema(t *testing.T, schemaManager *SchemaManager, schemaName string) {
	t.Helper()
	if err := schemaManager.DeleteSchema(schemaName); err != nil {
		t.Errorf("Failed to clean up the schema %q: %v", schemaName, err)
	}
}

func createTestSchema(t *testing.T, schemaManager *SchemaManager, schemaName string) {
	t.Helper()
	if err := schemaManager.CreateSchemaWithExecutor(schemaManager.db, schemaName); err != nil {
		t.Fatalf("Failed to create the test schema %q: %v", schemaName, err)
	}
}

func schemaExists(t *testing.T, schemaManager *SchemaManager, schemaName string) bool {
	t.Helper()
	exists, err := schemaManager.CheckSchemaExists(schemaName)
	if err != nil {
		t.Fatalf("Failed to check the existence of schema %q: %v", schemaName, err)
	}
	return exists
}

func assertSchemaExists(t *testing.T, schemaManager *SchemaManager, schemaName string) {
	t.Helper()
	if !schemaExists(t, schemaManager, schemaName) {
		t.Errorf("Expected schema %q to exist", schemaName)
	}
}

func assertSchemaNotExists(t *testing.T, schemaManager *SchemaManager, schemaName string) {
	t.Helper()
	if schemaExists(t, schemaManager, schemaName) {
		t.Errorf("Expected schema %q not to exist", schemaName)
	}
}

func TestOrphanSchemaRenamesSchema(t *testing.T) {
	schemaManager := newTestSchemaManager(t)
	schemaName := newTestTenantSchemaName()
	orphanedSchemaName := constants.ORPHANED_TENANT_SCHEMA_PREFIX + schemaName

	t.Cleanup(func() { deleteSchema(t, schemaManager, schemaName) })
	createTestSchema(t, schemaManager, schemaName)
	// DeleteSchema is idempotent, so this is harmless if orphaning never renamed the schema.
	t.Cleanup(func() { deleteSchema(t, schemaManager, orphanedSchemaName) })

	if err := schemaManager.OrphanSchema(schemaName); err != nil {
		t.Fatalf("Failed to orphan the schema: %v", err)
	}

	assertSchemaNotExists(t, schemaManager, schemaName)
	assertSchemaExists(t, schemaManager, orphanedSchemaName)
}

func TestOrphanSchemaFailsWhenSourceMissing(t *testing.T) {
	schemaManager := newTestSchemaManager(t)
	schemaName := newTestTenantSchemaName()

	err := schemaManager.OrphanSchema(schemaName)
	if err == nil {
		t.Fatal("Expected orphaning a schema that does not exist to fail")
	}
	if !isPgErrorCode(err, pgCodeInvalidSchemaName) {
		t.Errorf("Expected an undefined schema error, got: %v", err)
	}
	assertSchemaNotExists(t, schemaManager, constants.ORPHANED_TENANT_SCHEMA_PREFIX+schemaName)
}

// TestOrphanSchemaFailsWhenTargetExistsAndLeavesSourceIntact pins the asymmetry between the two
// error branches. A missing source means the work is already done, but a taken target means the
// live schema is still sitting there un-orphaned, so the failure must not be swallowed.
func TestOrphanSchemaFailsWhenTargetExistsAndLeavesSourceIntact(t *testing.T) {
	schemaManager := newTestSchemaManager(t)
	schemaName := newTestTenantSchemaName()
	orphanedSchemaName := constants.ORPHANED_TENANT_SCHEMA_PREFIX + schemaName

	t.Cleanup(func() { deleteSchema(t, schemaManager, schemaName) })
	createTestSchema(t, schemaManager, schemaName)
	t.Cleanup(func() { deleteSchema(t, schemaManager, orphanedSchemaName) })
	createTestSchema(t, schemaManager, orphanedSchemaName)

	err := schemaManager.OrphanSchema(schemaName)
	if err == nil {
		t.Fatal("Expected orphaning to fail when the orphaned schema name is already taken")
	}
	if !isPgErrorCode(err, pgCodeDuplicateSchema) {
		t.Errorf("Expected a duplicate schema error, got: %v", err)
	}

	assertSchemaExists(t, schemaManager, schemaName)
	assertSchemaExists(t, schemaManager, orphanedSchemaName)
}

func TestOrphanSchemaRejectsAlreadyOrphanedName(t *testing.T) {
	schemaManager := newTestSchemaManager(t)
	alreadyOrphanedSchemaName := constants.ORPHANED_TENANT_SCHEMA_PREFIX + newTestTenantSchemaName()

	if err := schemaManager.OrphanSchema(alreadyOrphanedSchemaName); err == nil {
		t.Fatal("Expected orphaning an already orphaned schema to fail")
	}
	// The guard runs before any statement, so no double prefixed schema can appear.
	assertSchemaNotExists(t, schemaManager, constants.ORPHANED_TENANT_SCHEMA_PREFIX+alreadyOrphanedSchemaName)
}

func TestDeleteSchemaIsIdempotent(t *testing.T) {
	schemaManager := newTestSchemaManager(t)
	schemaName := newTestTenantSchemaName()

	if err := schemaManager.DeleteSchema(schemaName); err != nil {
		t.Errorf("Expected deleting a schema that does not exist to succeed, got: %v", err)
	}

	t.Cleanup(func() { deleteSchema(t, schemaManager, schemaName) })
	createTestSchema(t, schemaManager, schemaName)
	if err := schemaManager.DeleteSchema(schemaName); err != nil {
		t.Fatalf("Failed to delete the schema: %v", err)
	}
	assertSchemaNotExists(t, schemaManager, schemaName)

	if err := schemaManager.DeleteSchema(schemaName); err != nil {
		t.Errorf("Expected a repeated delete to succeed, got: %v", err)
	}
}

func TestDeleteSchemaRequiresDevMode(t *testing.T) {
	devSchemaManager := newTestSchemaManagerWithDevMode(t, true)
	prodSchemaManager := newTestSchemaManagerWithDevMode(t, false)
	schemaName := newTestTenantSchemaName()

	t.Cleanup(func() { deleteSchema(t, devSchemaManager, schemaName) })
	createTestSchema(t, devSchemaManager, schemaName)

	if err := prodSchemaManager.DeleteSchema(schemaName); err == nil {
		t.Fatal("Expected deleting a schema outside dev mode to fail")
	}
	assertSchemaExists(t, devSchemaManager, schemaName)
}
