package devutils

import (
	"context"
	"errors"
	"fmt"
	"github.com/alermi/footfall-backend/internal/camerastatus"
	"github.com/alermi/footfall-backend/internal/config"
	"github.com/alermi/footfall-backend/internal/models"
	"github.com/alermi/footfall-backend/internal/service"
	"github.com/alermi/footfall-backend/internal/storage"
	"log/slog"
)

var errNotDevMode = errors.New("not in dev mode")

// SeededTenant is what SeedTenants created for one seedConfig entry. Camera is nil when that entry
// has no camera configured.
type SeededTenant struct {
	Tenant *models.Tenant
	Camera *models.Camera
}

// SeedTenants returns the tenants in seedConfig's order, so callers can tell them apart without
// relying on the order the database lists tenants in.
func SeedTenants(ctx context.Context, tenantManagementService *service.TenantManagementService, tenantServiceFactory *service.TenantServiceFactory, seedConfig config.SeedConfig) ([]*SeededTenant, error) {
	if !config.LoadAppConfig().DevMode {
		return nil, errNotDevMode
	}
	slog.Info("Seeding database...")

	seededTenants := make([]*SeededTenant, 0, len(seedConfig.Tenants))
	for i, tenantSeed := range seedConfig.Tenants {
		seededTenant, err := seedTenant(ctx, tenantManagementService, tenantServiceFactory, i+1, tenantSeed)
		if err != nil {
			return nil, err
		}
		seededTenants = append(seededTenants, seededTenant)
	}
	return seededTenants, nil
}

func seedTenant(ctx context.Context, tenantManagementService *service.TenantManagementService, tenantServiceFactory *service.TenantServiceFactory, number int, tenantSeed config.TenantSeed) (*SeededTenant, error) {
	tenant, err := tenantManagementService.CreateTenant(ctx, fmt.Sprintf("Tenant %d", number))
	if err != nil {
		return nil, fmt.Errorf("error creating tenant %d: %v", number, err)
	}

	// An unlinked tenant is the state POST /tenants leaves behind, and system admins can
	// still use it, so a missing organization doesn't stop the rest of the seed.
	if tenantSeed.ClerkOrgID != "" {
		if err := tenantManagementService.AssociateTenantWithClerkOrg(ctx, tenant.ID, tenantSeed.ClerkOrgID); err != nil {
			return nil, fmt.Errorf("error associating tenant %d with Clerk organization: %v", number, err)
		}
		// AssociateTenantWithClerkOrg doesn't update this record, and the caller gets it back.
		tenant.ClerkOrganizationId = &tenantSeed.ClerkOrgID
	} else {
		slog.Warn(fmt.Sprintf("Leaving tenant %[1]d unlinked: CLERK_ORG_%[1]d_ID not set", number))
	}

	tenantService, err := tenantServiceFactory.ForTenant(tenant.ID)
	if err != nil {
		return nil, fmt.Errorf("error on get tenant %d service: %v", number, err)
	}
	grouping, err := tenantService.CreateCameraGrouping(ctx, fmt.Sprintf("Org %d Building 1", number))
	if err != nil {
		return nil, fmt.Errorf("error on create camera grouping for tenant %d: %v", number, err)
	}

	// Cameras are optional dev fixtures. Seed whichever ones the developer has
	// configured and leave the tenant camera-less otherwise, so bootstrap still
	// succeeds with zero, one or two cameras available.
	if !tenantSeed.Camera.IsConfigured() {
		slog.Warn(fmt.Sprintf("Skipping camera seed for tenant %[1]d: TEST_P2P_ID_%[1]d, TEST_USERNAME_%[1]d, TEST_PASSWORD_%[1]d, TEST_PORT_%[1]d not set", number))
		return &SeededTenant{Tenant: tenant}, nil
	}
	camera, err := tenantService.CreateCamera(ctx, models.CameraCredentials{
		Username: tenantSeed.Camera.Username,
		Password: tenantSeed.Camera.Password,
	}, models.CameraConnectionConfig{
		P2pId:            tenantSeed.Camera.P2PId,
		Port:             tenantSeed.Camera.Port,
		DdnsIdServerAddr: "",
		P2pType:          "tutk",
		OemType:          "default",
		Protocol:         "https",
	}, []uint{grouping.ID})
	if err != nil {
		return nil, fmt.Errorf("error on create camera for tenant %d: %v", number, err)
	}
	return &SeededTenant{Tenant: tenant, Camera: camera}, nil
}

// ClearAllData deletes every tenant's secrets folder and schema, then the tenant management schema.
// It checks dev mode before anything else: the secrets folders go first, and deleting them has no
// dev-mode check of its own. Only the schema drops have one.
func ClearAllData(ctx context.Context, storageLayer storage.StorageLayer) error {
	if !config.LoadAppConfig().DevMode {
		return errNotDevMode
	}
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
		return fmt.Errorf("could not bootstrap the service layer: %w", err)
	}

	if err := removeAllTenantSecretFolders(storageLayer.SecretsStorage); err != nil {
		return fmt.Errorf("could not remove the tenant secret folders: %w", err)
	}
	if err := removeAllTenantSchemas(serviceLayer.TenantManagementService, storageLayer.SchemaManager); err != nil {
		return fmt.Errorf("could not remove the tenant schemas: %w", err)
	}
	if err := removeTenantManagementSchema(storageLayer.SchemaManager, storageLayer.TenantManagementStore); err != nil {
		return fmt.Errorf("could not remove the tenant management schema: %w", err)
	}
	return nil
}

func removeTenantManagementSchema(schemaManager *storage.SchemaManager, tenantManagementStore *storage.TenantManagementStore) error {
	mainSchemaName := tenantManagementStore.GetTenantManagementSchemaName()
	slog.Info("Removing base schema", "schema", mainSchemaName)
	schemaExists, err := schemaManager.CheckSchemaExists(mainSchemaName)
	if err != nil {
		slog.Error("Error on check schema exists", "error", err)
		return err
	}
	if !schemaExists {
		slog.Info("Schema does not exist. Nothing to remove.", "schema", mainSchemaName)
		return nil
	}
	err = schemaManager.DeleteSchema(mainSchemaName)
	if err != nil {
		slog.Error("Error on delete schema", "error", err)
		return err
	}
	slog.Info("Schema removed successfully", "schema", mainSchemaName)
	return nil
}

// TODO: Remove this function
func removeAllTenantSchemas(tenantManagementService *service.TenantManagementService, schemaManager *storage.SchemaManager) error {
	tenantSchemas, err := tenantManagementService.GetAllTenantSchemas()
	if err != nil {
		slog.Error("Error on get all tenant schemas", "error", err)
		return err
	}
	orphanedTenantSchemas, err := tenantManagementService.GetAllOrphanedTenantSchemas()
	if err != nil {
		slog.Error("Error on get all orphaned tenant schemas", "error", err)
		return err
	}

	for _, schema := range append(tenantSchemas, orphanedTenantSchemas...) {
		err = schemaManager.DeleteSchema(schema)
		if err != nil {
			slog.Error("Error on delete schema", "error", err)
			return err
		}
		slog.Info("Schema deleted successfully", "schema", schema)
	}
	return nil
}

// TODO: Delete
func removeAllTenantSecretFolders(secretsStorage *storage.SecretsStorage) error {
	folders, err := secretsStorage.GetAllFoldersInPath("/")
	if err != nil {
		slog.Error("Error listing folders", "error", err)
		return err
	}

	slog.Info("Found folders to delete", "count", len(folders))
	for _, folder := range folders {
		err = secretsStorage.DeleteFolderByID(folder.ID, "/")
		if err != nil {
			slog.Error("Error deleting folder", "folder", folder.Name, "error", err)
			return err
		}
		slog.Info("Folder deleted successfully", "folder", folder.Name)
	}
	return nil
}
