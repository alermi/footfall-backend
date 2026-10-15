package migrator

import (
	"context"
	"errors"
	"go-listen/internal/config"
	"go-listen/internal/storage"
	"testing"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
	"gorm.io/gorm"
)

func newTestDB(t *testing.T) *gorm.DB {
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
	return db
}

func tableExistsInSchema(t *testing.T, db *gorm.DB, schemaName string, tableName string) bool {
	t.Helper()
	var exists bool
	err := db.Raw(
		`SELECT EXISTS(SELECT 1 FROM information_schema.tables WHERE table_schema = ? AND table_name = ?)`,
		schemaName, tableName,
	).Scan(&exists).Error
	if err != nil {
		t.Fatalf("Failed to check whether %q.%q exists: %v", schemaName, tableName, err)
	}
	return exists
}

func tablesInSchema(t *testing.T, db *gorm.DB, schemaName string) []string {
	t.Helper()
	var tables []string
	if err := db.Raw(
		`SELECT table_name FROM information_schema.tables WHERE table_schema = ?`, schemaName,
	).Scan(&tables).Error; err != nil {
		t.Fatalf("Failed to list the tables in %q: %v", schemaName, err)
	}
	return tables
}

// TestMigrateTenantSchemaAppliesToTenantSchemaOnly checks that migrating a tenant adds no tables to
// "public". A migration that names public explicitly would put one table there for every tenant to
// share instead of one per tenant, and other tests would at best fail indirectly. A broken
// search_path pin in OpenScopedDBToSchema is caught here too, but it also leaves the tenant schema
// empty, which fails other tests anyway.
func TestMigrateTenantSchemaAppliesToTenantSchemaOnly(t *testing.T) {
	ctx := context.Background()
	db := newTestDB(t)

	baseDB := storage.BaseDB{DB: db}
	appConfig := config.LoadAppConfig()

	schemaManager, err := storage.NewSchemaManager(baseDB, appConfig.DevMode)
	if err != nil {
		t.Fatalf("Failed to create the schema manager: %v", err)
	}
	tenantMigrator := DBMigrator{}

	tenantID := uuid.New()
	tenantSchemaName, err := storage.GetSchemaNameFromTenantID(tenantID)
	if err != nil {
		t.Fatalf("Failed to derive the tenant schema name: %v", err)
	}

	publicTablesBefore := tablesInSchema(t, db, "public")

	t.Cleanup(func() {
		if err := schemaManager.DeleteSchema(tenantSchemaName); err != nil {
			t.Errorf("Failed to clean up the tenant schema %q: %v", tenantSchemaName, err)
		}
	})
	if err := schemaManager.CreateSchemaWithExecutor(baseDB, tenantSchemaName); err != nil {
		t.Fatalf("Failed to create the tenant schema: %v", err)
	}

	err = tenantMigrator.MigrateTenantSchema(ctx, tenantID)
	if errors.Is(err, goose.ErrNoMigrations) {
		t.Fatal("Expected versioned tenant migrations, but goose found none")
	}
	if err != nil {
		t.Fatalf("Failed to migrate the tenant schema: %v", err)
	}

	// goose records applied versions in its own table, which lands wherever search_path points.
	// Finding it inside the tenant schema is the direct proof that the connection was scoped.
	if !tableExistsInSchema(t, db, tenantSchemaName, "goose_db_version") {
		t.Errorf("Expected goose_db_version in %q; the migration connection was not scoped to the tenant schema", tenantSchemaName)
	}
	if len(tablesInSchema(t, db, tenantSchemaName)) <= 1 {
		t.Errorf("Expected the migrations to create tables in %q, found only %v", tenantSchemaName, tablesInSchema(t, db, tenantSchemaName))
	}
	if tableExistsInSchema(t, db, "public", "goose_db_version") && !containsTable(publicTablesBefore, "goose_db_version") {
		t.Error("Migrations leaked goose_db_version into the public schema")
	}
	for _, table := range tablesInSchema(t, db, "public") {
		if !containsTable(publicTablesBefore, table) {
			t.Errorf("Migrations leaked table %q into the public schema", table)
		}
	}
}

func containsTable(tables []string, tableName string) bool {
	for _, table := range tables {
		if table == tableName {
			return true
		}
	}
	return false
}
