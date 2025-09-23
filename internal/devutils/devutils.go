package devutils

import (
	"go-listen/internal/models"
	"go-listen/internal/storage"
	"log"
	"os"
	"strconv"
)

func SeedTenants(tenantManager *storage.TenantManager) {
	log.Println("Seeding database...")

	id1, _ := os.LookupEnv("TEST_P2P_ID_1")
	username1, _ := os.LookupEnv("TEST_USERNAME_1")
	password1, _ := os.LookupEnv("TEST_PASSWORD_1")
	port1, _ := os.LookupEnv("TEST_PORT_1")
	id2, _ := os.LookupEnv("TEST_P2P_ID_2")
	username2, _ := os.LookupEnv("TEST_USERNAME_2")
	password2, _ := os.LookupEnv("TEST_PASSWORD_2")
	port2, _ := os.LookupEnv("TEST_PORT_2")

	org1ID, _ := os.LookupEnv("CLERK_ORG_1_ID")
	org2ID, _ := os.LookupEnv("CLERK_ORG_2_ID")

	tenant1, err := tenantManager.InitializeTenant("Tenant 1")

	if err != nil {
		log.Println("Error on initialize tenant 1: ", err)
		return
	}

	tenant2, err := tenantManager.InitializeTenant("Tenant 2")
	if err != nil {
		log.Println("Error on initialize tenant 2: ", err)
		return
	}

	tenantId1 := tenant1.ID
	tenantId2 := tenant2.ID

	tenantManager.Tenants.SetClerkOrgID(tenantId1, org1ID)
	tenantManager.Tenants.SetClerkOrgID(tenantId2, org2ID)

	tenant1Storage, err := tenantManager.GetTenantConnection(tenantId1)
	if err != nil {
		log.Println("Error on get tenant 1 connection: ", err)
		return
	}
	tenant2Storage, err := tenantManager.GetTenantConnection(tenantId2)
	if err != nil {
		log.Println("Error on get tenant 2 connection: ", err)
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
	log.Println("Database seeded successfully.")
	log.Println("Seeding vault...")

	if err := tenant1Storage.TenantSecrets.StoreCameraCredentials(id1, username1, password1); err != nil {
		log.Println("Error while seeding vault:", err)
	}
	if err := tenant2Storage.TenantSecrets.StoreCameraCredentials(id2, username2, password2); err != nil {
		log.Println("Error while seeding vault:", err)
	}

	log.Println("Vault seeded successfully.")

	//Remove the connection to reset to the initial state. Let the main function create the connection
	log.Println("Removing org connections...")
	tenantManager.RemoveAllTenantConnections()
	log.Println("Org connections removed.")
}

func RemoveBaseSchema(tenantManager *storage.TenantManager) {
	mainSchemaName := tenantManager.Tenants.TenantManagementSchemaName
	log.Printf("Removing base schema %s...", mainSchemaName)
	schemaExists, err := tenantManager.SchemaManager.CheckSchemaExists(mainSchemaName)
	if err != nil {
		log.Panicf("Error on check schema exists. Code: %v", err)
	}
	if !schemaExists {
		log.Printf("Schema %s does not exist. Nothing to remove.", mainSchemaName)
		return
	}
	err = tenantManager.SchemaManager.DeleteSchema(mainSchemaName)
	if err != nil {
		log.Panicf("Error on delete schema. Code: %v", err)
	}
	log.Printf("Schema %s removed successfully", mainSchemaName)
}

// TODO: Remove this function
func RemoveAllTenantSchemas(tenantManager *storage.TenantManager) {
	tenantSchemas, err := tenantManager.GetAllTenantSchemas()
	if err != nil {
		log.Panicf("Error on get all tenant schemas. Code: %v", err)
	}

	for _, schema := range tenantSchemas {
		err = tenantManager.SchemaManager.DeleteSchema(schema)
		if err != nil {
			log.Panicf("Error on delete schema. Code: %v", err)
		}
		log.Printf("Schema %s deleted successfully", schema)
	}
}

// TODO: Delete
func RemoveAllTenantSecretFolders(secretsStorage *storage.SecretsStorage) {
	folders, err := secretsStorage.GetAllFoldersInPath("/")
	if err != nil {
		log.Printf("Error listing folders: %v", err)
		return
	}

	log.Printf("Found %d folders to delete", len(folders))
	for _, folder := range folders {
		err = secretsStorage.DeleteFolder(folder.ID, "/")
		if err != nil {
			log.Printf("Error deleting folder %s: %v", folder.Name, err)
			continue
		}
		log.Printf("Folder %s deleted successfully", folder.Name)
	}
}
