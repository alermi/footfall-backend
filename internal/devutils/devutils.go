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

type tenantFixture struct {
	number      int
	hasClerkOrg bool
	clerkOrgID  string
	hasCamera   bool
	p2pId       string
	username    string
	password    string
	port        int
}

func SeedTenants(ctx context.Context, tenantManagementService *service.TenantManagementService, tenantServiceFactory *service.TenantServiceFactory, seedConfig config.SeedConfig) error {
	slog.Info("Seeding database...")

	fixtures := []tenantFixture{
		{
			number:      1,
			hasClerkOrg: seedConfig.HasClerkOrgOne(),
			clerkOrgID:  seedConfig.ClerkOrg1ID,
			hasCamera:   seedConfig.HasCameraOne(),
			p2pId:       seedConfig.P2PId1,
			username:    seedConfig.Username1,
			password:    seedConfig.Password1,
			port:        seedConfig.Port1,
		},
		{
			number:      2,
			hasClerkOrg: seedConfig.HasClerkOrgTwo(),
			clerkOrgID:  seedConfig.ClerkOrg2ID,
			hasCamera:   seedConfig.HasCameraTwo(),
			p2pId:       seedConfig.P2PId2,
			username:    seedConfig.Username2,
			password:    seedConfig.Password2,
			port:        seedConfig.Port2,
		},
	}
	for _, fixture := range fixtures {
		if err := seedTenant(ctx, tenantManagementService, tenantServiceFactory, fixture); err != nil {
			return err
		}
	}
	return nil
}

func seedTenant(ctx context.Context, tenantManagementService *service.TenantManagementService, tenantServiceFactory *service.TenantServiceFactory, fixture tenantFixture) error {
	tenant, err := tenantManagementService.CreateTenant(ctx, fmt.Sprintf("Tenant %d", fixture.number))
	if err != nil {
		return fmt.Errorf("error creating tenant %d: %v", fixture.number, err)
	}

	// An unlinked tenant is the state POST /tenants leaves behind, and system admins can
	// still use it, so a missing organization doesn't stop the rest of the seed.
	if fixture.hasClerkOrg {
		if err := tenantManagementService.AssociateTenantWithClerkOrg(ctx, tenant.ID, fixture.clerkOrgID); err != nil {
			return fmt.Errorf("error associating tenant %d with Clerk organization: %v", fixture.number, err)
		}
	} else {
		slog.Warn(fmt.Sprintf("Leaving tenant %[1]d unlinked: CLERK_ORG_%[1]d_ID not set", fixture.number))
	}

	tenantService, err := tenantServiceFactory.ForTenant(tenant.ID)
	if err != nil {
		return fmt.Errorf("error on get tenant %d service: %v", fixture.number, err)
	}
	grouping, err := tenantService.CreateCameraGrouping(ctx, fmt.Sprintf("Org %d Building 1", fixture.number))
	if err != nil {
		return fmt.Errorf("error on create camera grouping for tenant %d: %v", fixture.number, err)
	}

	// Cameras are optional dev fixtures. Seed whichever ones the developer has
	// configured and leave the tenant camera-less otherwise, so bootstrap still
	// succeeds with zero, one or two cameras available.
	if !fixture.hasCamera {
		slog.Warn(fmt.Sprintf("Skipping camera seed for tenant %[1]d: TEST_P2P_ID_%[1]d, TEST_USERNAME_%[1]d, TEST_PASSWORD_%[1]d, TEST_PORT_%[1]d not set", fixture.number))
		return nil
	}
	err = tenantService.CreateCamera(ctx, models.CameraCredentials{
		Username: fixture.username,
		Password: fixture.password,
	}, models.CameraConnectionConfig{
		P2pId:            fixture.p2pId,
		Port:             fixture.port,
		DdnsIdServerAddr: "",
		P2pType:          "tutk",
		OemType:          "default",
		Protocol:         "https",
	}, grouping.ID)
	if err != nil {
		return fmt.Errorf("error on create camera for tenant %d: %v", fixture.number, err)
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
