package storage

import (
	"fmt"
	"log/slog"
	"time"

	"errors"

	"gorm.io/driver/postgres"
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

// TODO: Adjust these settings for only schema edits
func NewSchemaManager(dsn string, devMode bool) (*SchemaManager, error) {
	db, err := gorm.Open(postgres.Open(dsn))
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()

	if err != nil {
		return nil, err
	}
	//TODO: Revisit this number, now that we have a connection for each tenant/schema
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(50)
	//TODO: Figure out if the app dies after 5 minutes
	sqlDB.SetConnMaxLifetime(5 * time.Minute)

	return &SchemaManager{
		db:      db,
		devMode: devMode,
	}, nil
}

func (s *SchemaManager) CheckSchemaExists(schemaName string) (bool, error) {
	var exists bool
	err := s.db.Raw(`SELECT EXISTS(SELECT 1 FROM information_schema.schemata WHERE schema_name = ?)`, schemaName).Scan(&exists).Error
	if err != nil {
		slog.Error("Error checking schema existence", "error", err)
		return false, err
	}
	return exists, nil
}

// This function does not sanitize the schema name. It is the responsibility of the caller to sanitize the schema name.
func (s *SchemaManager) createSchema(schemaName string) error {
	// Check if the schema already exists
	exists, err := s.CheckSchemaExists(schemaName)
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
	//TODO: Make sure this is sanitized
	if err := s.db.Exec(fmt.Sprintf(`CREATE SCHEMA IF NOT EXISTS "%s"`, schemaName)).Error; err != nil {
		slog.Error("Failed to create schema", "error", err)
		return err
	}
	return nil
}

// TODO: Delete this. Do not use in production. Remove the connection and the clerk tenant instead so that data won't be fetched
func (s *SchemaManager) DeleteSchema(schemaName string) error {
	if !s.devMode {
		slog.Warn("Not in dev mode. Exiting...")
		return errors.New("not in dev mode")
	} // Check if the schema already exists
	exists, err := s.CheckSchemaExists(schemaName)
	if err != nil {
		slog.Error("Error checking schema existence", "error", err)
		return err
	}
	if !exists {
		slog.Info("Schema does not exist, skipping deletion", "schema", schemaName)
		return errors.New("schema does not exist")
	}
	//TODO: Make sure this is sanitized
	if err := s.db.Exec(fmt.Sprintf(`DROP SCHEMA IF EXISTS "%s" CASCADE`, schemaName)).Error; err != nil {
		slog.Error("Failed to drop schema", "error", err)
		return err
	}
	return nil
}

func (s *SchemaManager) getAllSchemas() ([]string, error) {
	var schemas []string
	if err := s.db.Raw(`SELECT schema_name FROM information_schema.schemata WHERE schema_name NOT IN ('pg_catalog', 'information_schema', 'pg_toast')`).Scan(&schemas).Error; err != nil {
		slog.Error("Error getting all schemas", "error", err)
		return nil, err
	}
	return schemas, nil
}
