package devutils

import (
	"context"
	"errors"
	"fmt"
	"go-listen/internal/camerastatus"
	"go-listen/internal/config"
	"go-listen/internal/models"
	"go-listen/internal/service"
	"go-listen/internal/storage"
	"log/slog"

	"github.com/google/uuid"
)

var errNotDevMode = errors.New("not in dev mode")

// SeededTenant is one tenant SeedTenants created. CameraID is nil when the developer has no camera
// configured for that tenant.
type SeededTenant struct {
	ID         uuid.UUID
	ClerkOrgID string
	CameraID   *uint
}

// SeedTenants returns Tenant 1 and then Tenant 2, so callers can tell them apart without relying on
// the order the database lists tenants in.
func SeedTenants(ctx context.Context, tenantManagementService *service.TenantManagementService, tenantServiceFactory *service.TenantServiceFactory) ([]SeededTenant, error) {
	if !config.LoadAppConfig().DevMode {
		return nil, errNotDevMode
	}
	slog.Info("Seeding database...")

	testConfig, err := config.LoadTestConfig()
	if err != nil {
		return nil, fmt.Errorf("failed to load test config: %v", err)
	}

	tenant1, err := tenantManagementService.CreateTenant(ctx, "Tenant 1")

	if err != nil {
		return nil, fmt.Errorf("error creating tenant 1: %v", err)
	}

	tenant2, err := tenantManagementService.CreateTenant(ctx, "Tenant 2")
	if err != nil {
		return nil, fmt.Errorf("error creating tenant 2: %v", err)
	}

	tenantId1 := tenant1.ID
	tenantId2 := tenant2.ID

	if err := tenantManagementService.AssociateTenantWithClerkOrg(ctx, tenantId1, testConfig.ClerkOrg1ID); err != nil {
		return nil, fmt.Errorf("error associating tenant 1 with Clerk organization: %v", err)
	}
	if err := tenantManagementService.AssociateTenantWithClerkOrg(ctx, tenantId2, testConfig.ClerkOrg2ID); err != nil {
		return nil, fmt.Errorf("error associating tenant 2 with Clerk organization: %v", err)
	}
	seeded := []SeededTenant{
		{ID: tenantId1, ClerkOrgID: testConfig.ClerkOrg1ID},
		{ID: tenantId2, ClerkOrgID: testConfig.ClerkOrg2ID},
	}

	tenant1Service, err := tenantServiceFactory.ForTenant(tenantId1)
	if err != nil {
		return nil, fmt.Errorf("error on get tenant 1 service: %v", err)
	}
	tenant2Service, err := tenantServiceFactory.ForTenant(tenantId2)
	if err != nil {
		return nil, fmt.Errorf("error on get tenant 2 service: %v", err)
	}
	org1Grouping1, err := tenant1Service.CreateCameraGrouping(ctx, "Org 1 Building 1")
	if err != nil {
		return nil, fmt.Errorf("error on create camera grouping for tenant 1: %v", err)
	}
	org2Grouping1, err := tenant2Service.CreateCameraGrouping(ctx, "Org 2 Building 1")
	if err != nil {
		return nil, fmt.Errorf("error on create camera grouping for tenant 2: %v", err)
	}

	// Cameras are optional dev fixtures. Seed whichever ones the developer has
	// configured and leave the tenant camera-less otherwise, so bootstrap still
	// succeeds with zero, one or two cameras available.
	if testConfig.HasCameraOne() {
		camera, err := tenant1Service.CreateCamera(ctx, models.CameraCredentials{
			Username: testConfig.Username1,
			Password: testConfig.Password1,
		}, models.CameraConnectionConfig{
			P2pId:            testConfig.P2PId1,
			Port:             testConfig.Port1,
			DdnsIdServerAddr: "",
			P2pType:          "tutk",
			OemType:          "default",
			Protocol:         "https",
		}, []uint{org1Grouping1.ID})
		if err != nil {
			return nil, fmt.Errorf("error on create camera for tenant 1: %v", err)
		}
		seeded[0].CameraID = &camera.ID
	} else {
		slog.Warn("Skipping camera seed for tenant 1: TEST_P2P_ID_1, TEST_USERNAME_1, TEST_PASSWORD_1, TEST_PORT_1 not set")
	}

	if testConfig.HasCameraTwo() {
		camera, err := tenant2Service.CreateCamera(ctx, models.CameraCredentials{
			Username: testConfig.Username2,
			Password: testConfig.Password2,
		}, models.CameraConnectionConfig{
			P2pId:            testConfig.P2PId2,
			Port:             testConfig.Port2,
			DdnsIdServerAddr: "",
			P2pType:          "tutk",
			OemType:          "default",
			Protocol:         "https",
		}, []uint{org2Grouping1.ID})
		if err != nil {
			return nil, fmt.Errorf("error on create camera for tenant 2: %v", err)
		}
		seeded[1].CameraID = &camera.ID
	} else {
		slog.Warn("Skipping camera seed for tenant 2: TEST_P2P_ID_2, TEST_USERNAME_2, TEST_PASSWORD_2, TEST_PORT_2 not set")
	}
	return seeded, nil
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
