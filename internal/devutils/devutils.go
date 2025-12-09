package devutils

import (
	"go-listen/internal/models"
	"go-listen/internal/storage"
	"log/slog"
	"os"
	"strconv"
)

func SeedTenants(tenantManager *storage.TenantManager) {
	slog.Info("Seeding database...")

	id1, ok := os.LookupEnv("TEST_P2P_ID_1")
	if !ok {
		slog.Error("TEST_P2P_ID_1 not found")
		return
	}
	username1, ok := os.LookupEnv("TEST_USERNAME_1")
	if !ok {
		slog.Error("TEST_USERNAME_1 not found")
		return
	}

	password1, ok := os.LookupEnv("TEST_PASSWORD_1")
	if !ok {
		slog.Error("TEST_PASSWORD_1 not found")
		return
	}
	port1, ok := os.LookupEnv("TEST_PORT_1")
	if !ok {
		slog.Error("TEST_PORT_1 not found")
		return
	}
	id2, ok := os.LookupEnv("TEST_P2P_ID_2")
	if !ok {
		slog.Error("TEST_P2P_ID_2 not found")
		return
	}
	username2, ok := os.LookupEnv("TEST_USERNAME_2")
	if !ok {
		slog.Error("TEST_USERNAME_2 not found")
		return
	}
	password2, ok := os.LookupEnv("TEST_PASSWORD_2")
	if !ok {
		slog.Error("TEST_PASSWORD_2 not found")
		return
	}
	port2, ok := os.LookupEnv("TEST_PORT_2")
	if !ok {
		slog.Error("TEST_PORT_2 not found")
		return
	}
	org1ID, ok := os.LookupEnv("CLERK_ORG_1_ID")
	if !ok {
		slog.Error("CLERK_ORG_1_ID not found")
		return
	}
	org2ID, ok := os.LookupEnv("CLERK_ORG_2_ID")
	if !ok {
		slog.Error("CLERK_ORG_2_ID not found")
		return
	}

	tenant1, err := tenantManager.InitializeTenant("Tenant 1")

	if err != nil {
		slog.Error("Error on initialize tenant 1", "error", err)
		return
	}

	tenant2, err := tenantManager.InitializeTenant("Tenant 2")
	if err != nil {
		slog.Error("Error on initialize tenant 2", "error", err)
		return
	}

	tenantId1 := tenant1.ID
	tenantId2 := tenant2.ID

	tenantManager.Tenants.SetClerkOrgID(tenantId1, org1ID)
	tenantManager.Tenants.SetClerkOrgID(tenantId2, org2ID)

	tenant1Storage, err := tenantManager.GetTenantConnection(tenantId1)
	if err != nil {
		slog.Error("Error on get tenant 1 connection", "error", err)
		return
	}
	tenant2Storage, err := tenantManager.GetTenantConnection(tenantId2)
	if err != nil {
		slog.Error("Error on get tenant 2 connection", "error", err)
		return
	}

	port1IntValue, _ := strconv.Atoi(port1)
	port2IntValue, _ := strconv.Atoi(port2)

	org1Grouping1 := &models.CameraGrouping{
		Name: "Org 1 Building 1",
	}
	org2Grouping1 := &models.CameraGrouping{
		Name: "Org 2 Building 1",
	}

	tenant1Storage.TenantDB.InsertCameraGrouping(org1Grouping1)

	tenant2Storage.TenantDB.InsertCameraGrouping(org2Grouping1)

	tenant1Storage.TenantDB.InsertCamera(&models.Camera{
		P2pId:            id1,
		Port:             port1IntValue,
		CameraGroupingId: org1Grouping1.ID,
		DdnsIdServerAddr: "",
		P2pType:          "tutk",
		OemType:          "default",
		Protocol:         "https",
	})

	tenant2Storage.TenantDB.InsertCamera(&models.Camera{
		P2pId:            id2,
		Port:             port2IntValue,
		CameraGroupingId: org2Grouping1.ID,
		DdnsIdServerAddr: "",
		P2pType:          "tutk",
		OemType:          "default",
		Protocol:         "https",
	})
	slog.Info("Database seeded successfully.")
	slog.Info("Seeding vault...")

	if err := tenant1Storage.TenantSecrets.StoreCameraCredentials(id1, username1, password1); err != nil {
		slog.Error("Error while seeding vault", "error", err)
	}
	if err := tenant2Storage.TenantSecrets.StoreCameraCredentials(id2, username2, password2); err != nil {
		slog.Error("Error while seeding vault", "error", err)
	}

	slog.Info("Vault seeded successfully.")

	//Remove the connection to reset to the initial state. Let the main function create the connection
	slog.Info("Removing org connections...")
	tenantManager.RemoveAllTenantConnections()
	slog.Info("Org connections removed.")
}

func RemoveBaseSchema(tenantManager *storage.TenantManager) {
	mainSchemaName := tenantManager.Tenants.TenantManagementSchemaName
	slog.Info("Removing base schema", "schema", mainSchemaName)
	schemaExists, err := tenantManager.SchemaManager.CheckSchemaExists(mainSchemaName)
	if err != nil {
		slog.Error("Error on check schema exists", "error", err)
		panic(err)
	}
	if !schemaExists {
		slog.Info("Schema does not exist. Nothing to remove.", "schema", mainSchemaName)
		return
	}
	err = tenantManager.SchemaManager.DeleteSchema(mainSchemaName)
	if err != nil {
		slog.Error("Error on delete schema", "error", err)
		panic(err)
	}
	slog.Info("Schema removed successfully", "schema", mainSchemaName)
}

// TODO: Remove this function
func RemoveAllTenantSchemas(tenantManager *storage.TenantManager) {
	tenantSchemas, err := tenantManager.GetAllTenantSchemas()
	if err != nil {
		slog.Error("Error on get all tenant schemas", "error", err)
		panic(err)
	}

	for _, schema := range tenantSchemas {
		err = tenantManager.SchemaManager.DeleteSchema(schema)
		if err != nil {
			slog.Error("Error on delete schema", "error", err)
			panic(err)
		}
		slog.Info("Schema deleted successfully", "schema", schema)
	}
}

// TODO: Delete
func RemoveAllTenantSecretFolders(secretsStorage *storage.SecretsStorage) {
	folders, err := secretsStorage.GetAllFoldersInPath("/")
	if err != nil {
		slog.Error("Error listing folders", "error", err)
		return
	}

	slog.Info("Found folders to delete", "count", len(folders))
	for _, folder := range folders {
		err = secretsStorage.DeleteFolder(folder.ID, "/")
		if err != nil {
			slog.Error("Error deleting folder", "folder", folder.Name, "error", err)
			continue
		}
		slog.Info("Folder deleted successfully", "folder", folder.Name)
	}
}
