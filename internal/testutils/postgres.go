package testutils

import (
	"context"
	"fmt"
	"github.com/alermi/footfall-backend/internal/config"
	"github.com/alermi/footfall-backend/internal/models"
	"github.com/alermi/footfall-backend/internal/storage"
	"testing"

	"github.com/google/uuid"
)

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
		t.Fatalf("Expected tables in %q, found none", schemaName)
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
