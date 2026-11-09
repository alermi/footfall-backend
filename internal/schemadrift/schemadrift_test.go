package schemadrift

import (
	"context"
	"strings"
	"testing"

	"github.com/alermi/footfall-backend/internal/config"
	"github.com/alermi/footfall-backend/internal/migrator"
	"github.com/alermi/footfall-backend/internal/storage"
	"github.com/alermi/footfall-backend/internal/testutils"

	"github.com/google/uuid"
)

// schemaBuilder creates a scratch schema and returns its name. The name is returned even when the
// build fails, so the caller can still clean up a schema that was created before the failure.
type schemaBuilder func() (string, error)

// TestSchemaDrift builds each domain's schema twice, once from the GORM models and once from the
// goose migrations, and fails if the two disagree. It is the only thing standing between a model
// change and a migration chain that silently no longer matches it.
func TestSchemaDrift(t *testing.T) {
	ctx := context.Background()
	baseDB := testutils.NewTestBaseDB(t)
	schemaManager, err := storage.NewSchemaManager(baseDB, config.LoadAppConfig().DevMode)
	if err != nil {
		t.Fatalf("Failed to create the schema manager: %v", err)
	}
	dbMigrator := &migrator.DBMigrator{}

	testCases := []struct {
		name           string
		fromModels     schemaBuilder
		fromMigrations schemaBuilder
	}{
		{
			name: "tenant",
			fromModels: func() (string, error) {
				return testutils.CreateScratchTenantSchema(ctx, uuid.New(), baseDB)
			},
			fromMigrations: func() (string, error) {
				// Unlike the testutils helpers, the migrator does not create the schema it targets:
				// in production the tenant creation flow commits it first.
				tenantID := uuid.New()
				schemaName, err := storage.GetSchemaNameFromTenantID(tenantID)
				if err != nil {
					return "", err
				}
				if err := schemaManager.CreateSchemaWithExecutor(baseDB, schemaName); err != nil {
					return "", err
				}
				return schemaName, dbMigrator.MigrateTenantSchema(ctx, tenantID)
			},
		},
		{
			name: "tenantmanagement",
			fromModels: func() (string, error) {
				schemaName := scratchSchemaName("drift_models")
				return schemaName, testutils.CreateScratchTenantManagementSchema(ctx, schemaName, baseDB)
			},
			fromMigrations: func() (string, error) {
				schemaName := scratchSchemaName("drift_chain")
				if err := schemaManager.CreateSchemaWithExecutor(baseDB, schemaName); err != nil {
					return "", err
				}
				return schemaName, dbMigrator.MigrateTenantManagementSchema(ctx, schemaName)
			},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			modelsSchema := buildSchema(t, schemaManager, "models", testCase.fromModels)
			migrationsSchema := buildSchema(t, schemaManager, "migrations", testCase.fromMigrations)

			// Two empty schemas compare as equal, so a build that quietly produced nothing would
			// otherwise read as a pass.
			testutils.AssertSchemaHasTables(t, baseDB, modelsSchema)
			testutils.AssertSchemaHasTables(t, baseDB, migrationsSchema)

			fromModels, err := Take(baseDB, modelsSchema)
			if err != nil {
				t.Fatalf("Failed to snapshot the schema built from the models: %v", err)
			}
			fromMigrations, err := Take(baseDB, migrationsSchema)
			if err != nil {
				t.Fatalf("Failed to snapshot the schema built from the migrations: %v", err)
			}

			if diffs := Diff(fromModels, fromMigrations); len(diffs) > 0 {
				t.Errorf("The %s models and migrations describe different schemas:\n  %s",
					testCase.name, strings.Join(diffs, "\n  "))
			}
		})
	}
}

func buildSchema(t *testing.T, schemaManager *storage.SchemaManager, label string, build schemaBuilder) string {
	t.Helper()
	schemaName, err := build()
	if schemaName != "" {
		t.Cleanup(func() {
			if err := schemaManager.DeleteSchema(schemaName); err != nil {
				t.Errorf("Failed to drop the %s scratch schema %q: %v", label, schemaName, err)
			}
		})
	}
	if err != nil {
		t.Fatalf("Failed to build the schema from the %s: %v", label, err)
	}
	return schemaName
}

// scratchSchemaName keeps the two sides of a comparison free of dashes, so Postgres renders both
// bare rather than one quoted, and normalisation stays symmetric.
func scratchSchemaName(prefix string) string {
	return prefix + "_" + strings.ReplaceAll(uuid.NewString(), "-", "")
}
