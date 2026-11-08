// Command migrate brings every schema in the database up to date: first the tenant management
// schema, then one pass per tenant.
//
// The order is not incidental, which is why this is one command rather than two. The list of
// tenants lives in the tenant management schema, so that schema has to exist and be current before
// the per tenant pass can even read what it needs to migrate.
//
// It is safe to re-run. goose records applied versions in each schema, so a run that fails partway
// through the fleet picks up where it left off rather than repeating work.
package main

import (
	"context"
	"github.com/alermi/footfall-backend/internal/camerastatus"
	"github.com/alermi/footfall-backend/internal/service"
	"github.com/alermi/footfall-backend/internal/storage"
	"log/slog"
	"os"
)

func main() {
	ctx := context.Background()
	storageLayer, err := storage.BootstrapStorageLayerFromEnv(ctx)
	if err != nil {
		slog.Error("Error on bootstrap storage", "error", err)
		os.Exit(1)
	}
	defer storageLayer.Close()
	serviceLayer, err := service.BootstrapServiceLayer(ctx, service.ServiceDependencies{
		AuthService:                nil,
		BaseStore:                  storageLayer.BaseStore,
		TenantManagementRepository: storageLayer.TenantManagementRepository,
		TenantManagementStore:      storageLayer.TenantManagementStore,
		SecretsStorage:             storageLayer.SecretsStorage,
		SchemaManager:              storageLayer.SchemaManager,
		TenantRepository:           storageLayer.TenantRepository,
		TenantStore:                storageLayer.TenantStore,
		ActivityFetcher:            nil,
		CameraStatusMapProvider:    camerastatus.NewCameraStatusMap,
	})
	if err != nil {
		slog.Error("Error on bootstrap service", "error", err)
		os.Exit(1)
	}

	// Creates the schema when it is missing, so this works on an empty database too.
	if err := serviceLayer.TenantManagementService.MigrateTenantManagementSchema(ctx); err != nil {
		slog.Error("Error on migrate tenant management schema", "error", err)
		os.Exit(1)
	}
	slog.Info("Tenant management schema migrated successfully")

	allTenants, err := serviceLayer.TenantManagementService.GetAllTenants(ctx)
	if err != nil {
		slog.Error("Error on get all tenants", "error", err)
		os.Exit(1)
	}

	for _, tenant := range allTenants {
		if err := serviceLayer.TenantManagementService.MigrateTenantSchema(ctx, tenant.ID); err != nil {
			slog.Error("Error on migrate DB for tenant", "tenant_id", tenant.ID.String(), "error", err)
			os.Exit(1)
		}
		slog.Info("Tenant migrated successfully", "tenant_id", tenant.ID.String())
	}
	slog.Info("All schemas migrated successfully", "tenant_count", len(allTenants))
}
