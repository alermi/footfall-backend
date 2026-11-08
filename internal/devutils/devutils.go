package devutils

import (
	"context"
	"fmt"
	"github.com/alermi/footfall-backend/internal/config"
	"github.com/alermi/footfall-backend/internal/models"
	"github.com/alermi/footfall-backend/internal/service"
	"github.com/alermi/footfall-backend/internal/storage"
	"log/slog"
)

func SeedTenants(ctx context.Context, tenantManagementService *service.TenantManagementService, tenantServiceFactory *service.TenantServiceFactory) error {
	slog.Info("Seeding database...")

	testConfig, err := config.LoadTestConfig()
	if err != nil {
		return fmt.Errorf("failed to load test config: %v", err)
	}

	tenant1, err := tenantManagementService.CreateTenant(ctx, "Tenant 1")

	if err != nil {
		return fmt.Errorf("error creating tenant 1: %v", err)
	}

	tenant2, err := tenantManagementService.CreateTenant(ctx, "Tenant 2")
	if err != nil {
		return fmt.Errorf("error creating tenant 2: %v", err)
	}

	tenantId1 := tenant1.ID
	tenantId2 := tenant2.ID

	if err := tenantManagementService.AssociateTenantWithClerkOrg(ctx, tenantId1, testConfig.ClerkOrg1ID); err != nil {
		return fmt.Errorf("error associating tenant 1 with Clerk organization: %v", err)
	}
	if err := tenantManagementService.AssociateTenantWithClerkOrg(ctx, tenantId2, testConfig.ClerkOrg2ID); err != nil {
		return fmt.Errorf("error associating tenant 2 with Clerk organization: %v", err)
	}

	tenant1Service, err := tenantServiceFactory.ForTenant(tenantId1)
	if err != nil {
		return fmt.Errorf("error on get tenant 1 service: %v", err)
	}
	tenant2Service, err := tenantServiceFactory.ForTenant(tenantId2)
	if err != nil {
		return fmt.Errorf("error on get tenant 2 service: %v", err)
	}
	org1Grouping1, err := tenant1Service.CreateCameraGrouping(ctx, "Org 1 Building 1")
	if err != nil {
		return fmt.Errorf("error on create camera grouping for tenant 1: %v", err)
	}
	org2Grouping1, err := tenant2Service.CreateCameraGrouping(ctx, "Org 2 Building 1")
	if err != nil {
		return fmt.Errorf("error on create camera grouping for tenant 2: %v", err)
	}

	// Cameras are optional dev fixtures. Seed whichever ones the developer has
	// configured and leave the tenant camera-less otherwise, so bootstrap still
	// succeeds with zero, one or two cameras available.
	if testConfig.HasCameraOne() {
		err = tenant1Service.CreateCamera(ctx, models.CameraCredentials{
			Username: testConfig.Username1,
			Password: testConfig.Password1,
		}, models.CameraConnectionConfig{
			P2pId:            testConfig.P2PId1,
			Port:             testConfig.Port1,
			DdnsIdServerAddr: "",
			P2pType:          "tutk",
			OemType:          "default",
			Protocol:         "https",
		}, org1Grouping1.ID)
		if err != nil {
			return fmt.Errorf("error on create camera for tenant 1: %v", err)
		}
	} else {
		slog.Warn("Skipping camera seed for tenant 1: TEST_P2P_ID_1, TEST_USERNAME_1, TEST_PASSWORD_1, TEST_PORT_1 not set")
	}

	if testConfig.HasCameraTwo() {
		err = tenant2Service.CreateCamera(ctx, models.CameraCredentials{
			Username: testConfig.Username2,
			Password: testConfig.Password2,
		}, models.CameraConnectionConfig{
			P2pId:            testConfig.P2PId2,
			Port:             testConfig.Port2,
			DdnsIdServerAddr: "",
			P2pType:          "tutk",
			OemType:          "default",
			Protocol:         "https",
		}, org2Grouping1.ID)
		if err != nil {
			return fmt.Errorf("error on create camera for tenant 2: %v", err)
		}
	} else {
		slog.Warn("Skipping camera seed for tenant 2: TEST_P2P_ID_2, TEST_USERNAME_2, TEST_PASSWORD_2, TEST_PORT_2 not set")
	}
	return nil
}

func RemoveTenantManagementSchema(schemaManager *storage.SchemaManager, tenantManagementStore *storage.TenantManagementStore) error {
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
func RemoveAllTenantSchemas(tenantManagementService *service.TenantManagementService, schemaManager *storage.SchemaManager) error {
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
func RemoveAllTenantSecretFolders(secretsStorage *storage.SecretsStorage) error {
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
