package migrator

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"github.com/alermi/footfall-backend/internal/config"
	"github.com/alermi/footfall-backend/internal/migrator/tenant"
	"github.com/alermi/footfall-backend/internal/migrator/tenantmanagement"
	"github.com/alermi/footfall-backend/internal/storage"
	"log/slog"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"
)

// migrateSchema is shared by every domain, so its errors stay domain agnostic. Callers name the
// schema they were migrating when they wrap.
func migrateSchema(ctx context.Context, scopedDB *sql.DB, migrations embed.FS) error {
	p, err := goose.NewProvider(goose.DialectPostgres, scopedDB, migrations, goose.WithSlog(slog.Default()))
	if err != nil {
		return fmt.Errorf("could not create migration provider: %w", err)
	}
	results, err := p.Up(ctx)
	if err != nil {
		return fmt.Errorf("could not apply migrations: %w", err)
	}
	slog.Info("Migration results", "results", results)
	return nil
}

func openScopedDBToSchema(schemaName string) (*sql.DB, error) {
	// An empty name would pin search_path to an empty identifier, so every unqualified statement
	// would fail with "no schema has been selected to create in". Fail here, where the cause is
	// still obvious.
	if schemaName == "" {
		return nil, errors.New("schemaName is empty")
	}
	dbConfig, err := config.LoadDatabaseConfig()
	if err != nil {
		return nil, fmt.Errorf("could not load the database config: %w", err)
	}
	db, err := storage.OpenScopedDBToSchema(schemaName, dbConfig.DSN)
	if err != nil {
		return nil, fmt.Errorf("could not open a connection scoped to schema %q: %w", schemaName, err)
	}
	return db, nil
}

// DBMigrator applies the goose migrations for a domain to a single schema, by opening a connection
// whose search_path is pinned to that schema.
type DBMigrator struct{}

func (m *DBMigrator) MigrateTenantSchema(ctx context.Context, tenantID uuid.UUID) error {
	schemaName, err := storage.GetSchemaNameFromTenantID(tenantID)
	if err != nil {
		return fmt.Errorf("could not derive the schema name for tenant %s: %w", tenantID, err)
	}
	scopedDB, err := openScopedDBToSchema(schemaName)
	if err != nil {
		return err
	}
	defer scopedDB.Close()
	if err := migrateSchema(ctx, scopedDB, tenant.Migrations); err != nil {
		return fmt.Errorf("could not migrate the schema for tenant %s: %w", tenantID, err)
	}
	return nil
}

// MigrateTenantManagementSchema takes the schema name rather than reading it from the environment,
// so the caller that owns that name stays the single source of truth for it. TenantManagementStore
// is constructed with the name in production, and tests point this at a scratch schema.
func (m *DBMigrator) MigrateTenantManagementSchema(ctx context.Context, schemaName string) error {
	scopedDB, err := openScopedDBToSchema(schemaName)
	if err != nil {
		return err
	}
	defer scopedDB.Close()
	if err := migrateSchema(ctx, scopedDB, tenantmanagement.Migrations); err != nil {
		return fmt.Errorf("could not migrate the tenant management schema %q: %w", schemaName, err)
	}
	return nil
}
