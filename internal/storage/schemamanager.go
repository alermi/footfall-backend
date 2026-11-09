package storage

import (
	"fmt"
	"github.com/alermi/footfall-backend/internal/constants"
	"log/slog"
	"strings"

	"errors"

	"github.com/lib/pq"
	"gorm.io/gorm"
)

type SQLExecutor interface {
	Exec(query string, args ...interface{}) *gorm.DB
	Raw(query string, args ...interface{}) *gorm.DB
}

type SchemaManager struct {
	db      SQLExecutor
	devMode bool
}

//TODO: Pass in context to the db operations here

// TODO: Adjust these settings for only schema edits
func NewSchemaManager(baseDB SQLExecutor, devMode bool) (*SchemaManager, error) {

	return &SchemaManager{
		db:      baseDB,
		devMode: devMode,
	}, nil
}

func (s *SchemaManager) CheckSchemaExists(schemaName string) (bool, error) {
	return s.CheckSchemaExistsWithExecutor(s.db, schemaName)
}

func (s *SchemaManager) CheckSchemaExistsWithExecutor(db SQLExecutor, schemaName string) (bool, error) {
	var exists bool
	err := db.Raw(`SELECT EXISTS(SELECT 1 FROM information_schema.schemata WHERE schema_name = ?)`, schemaName).Scan(&exists).Error
	if err != nil {
		slog.Error("Error checking schema existence", "error", err)
		return false, err
	}
	return exists, nil
}

// CreateSchemaWithExecutor creates a new schema using the provided executor.
// The schema name is sanitized using pq.QuoteIdentifier to prevent SQL injection.
func (s *SchemaManager) CreateSchemaWithExecutor(db SQLExecutor, schemaName string) error { // Check if the schema already exists
	exists, err := s.CheckSchemaExistsWithExecutor(db, schemaName)
	if err != nil {
		slog.Error("Error checking schema existence", "error", err)
		return err
	}
	if exists {
		slog.Info("Schema already exists, skipping creation", "schema", schemaName)
		return errors.New("cannot create schema: schema already exists")
	}
	// Create the schema
	slog.Info("Creating schema", "schema", schemaName)
	if err := db.Exec(fmt.Sprintf(`CREATE SCHEMA %s`, pq.QuoteIdentifier(schemaName))).Error; err != nil {
		slog.Error("Failed to create schema", "error", err)
		return err
	}
	return nil
}

func (s *SchemaManager) DeleteSchemaWithExecutor(db SQLExecutor, schemaName string) error {
	if !s.devMode {
		slog.Warn("Not in dev mode. Exiting...")
		return errors.New("not in dev mode")
	}
	if err := db.Exec(fmt.Sprintf(`DROP SCHEMA IF EXISTS %s CASCADE`, pq.QuoteIdentifier(schemaName))).Error; err != nil {
		slog.Error("Failed to drop schema", "error", err)
		return err
	}
	return nil
}

func (s *SchemaManager) DeleteSchema(schemaName string) error {
	return s.DeleteSchemaWithExecutor(s.db, schemaName)
}

func (s *SchemaManager) OrphanSchema(schemaName string) error {
	if strings.HasPrefix(schemaName, constants.ORPHANED_TENANT_SCHEMA_PREFIX) {
		return fmt.Errorf("cannot orphan schema %s as it is already orphaned", schemaName)
	}

	alteredSchemaName := fmt.Sprintf("%s%s", constants.ORPHANED_TENANT_SCHEMA_PREFIX, schemaName)

	slog.Info("Orphaning schema", "schema", schemaName)
	err := s.db.Exec(fmt.Sprintf(`ALTER SCHEMA %s RENAME TO %s`, pq.QuoteIdentifier(schemaName), pq.QuoteIdentifier(alteredSchemaName))).Error
	if err == nil {
		return nil
	}

	if isPgErrorCode(err, pgCodeInvalidSchemaName) {
		return fmt.Errorf("cannot orphan schema %s: schema does not exist: %w", schemaName, err)
	}
	if isPgErrorCode(err, pgCodeDuplicateSchema) {
		return fmt.Errorf("cannot orphan schema %s: %s already exists: %w", schemaName, alteredSchemaName, err)
	}
	return fmt.Errorf("failed to orphan schema: %w", err)
}

func (s *SchemaManager) GetAllSchemas() ([]string, error) {
	var schemas []string
	if err := s.db.Raw(`SELECT schema_name FROM information_schema.schemata WHERE schema_name NOT IN ('pg_catalog', 'information_schema', 'pg_toast')`).Scan(&schemas).Error; err != nil {
		slog.Error("Error getting all schemas", "error", err)
		return nil, err
	}
	return schemas, nil
}
