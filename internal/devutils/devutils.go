package devutils

import (
	"go-listen/internal/models"
	"go-listen/internal/storage"
	"go-listen/internal/tenantmanager"
	"log"
	"os"
	"strconv"
)

func SeedTenants(storage *storage.Storage, secretsStorage *storage.SecretsStorage) {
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

	tenantManager := tenantmanager.NewManager()
	tenant1, err := tenantManager.InitializeTenant("Tenant 1", storage, storage.SecretsStorage)

	if err != nil {
		log.Println("Error on initialize tenant 1: ", err)
		return
	}

	tenant2, err := tenantManager.InitializeTenant("Tenant 2", storage, storage.SecretsStorage)
	if err != nil {
		log.Println("Error on initialize tenant 2: ", err)
		return
	}

	tenantId1 := tenant1.ID
	tenantId2 := tenant2.ID

	storage.SetClerkOrgID(tenantId1, org1ID)
	storage.SetClerkOrgID(tenantId2, org2ID)

	tenant1Storage, err := storage.GetTenantConnection(tenantId1)
	if err != nil {
		log.Println("Error on get tenant 1 connection: ", err)
		return
	}
	tenant2Storage, err := storage.GetTenantConnection(tenantId2)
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

	tenant1Storage.InsertCameraGrouping(org1Grouping1)

	tenant2Storage.InsertCameraGrouping(org2Grouping1)

	tenant1Storage.InsertCamera(&models.Camera{
		P2pId:            id1,
		Port:             port1IntValue,
		CameraGroupingId: org1Grouping1.ID,
		DdnsIdServerAddr: "",
		P2pType:          "tutk",
		OemType:          "default",
		Protocol:         "https",
	})

	tenant2Storage.InsertCamera(&models.Camera{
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

	if err := tenant1Storage.StoreCameraCredentials(id1, username1, password1); err != nil {
		log.Println("Error while seeding vault:", err)
	}
	if err := tenant2Storage.StoreCameraCredentials(id2, username2, password2); err != nil {
		log.Println("Error while seeding vault:", err)
	}

	log.Println("Vault seeded successfully.")

	//Remove the connection to reset to the initial state. Let the main function create the connection
	log.Println("Removing org connections...")
	storage.RemoveAllTenantConnections()
	log.Println("Org connections removed.")
}

func CreateBaseSchema(storage *storage.Storage, mainSchemaName string) {
	log.Printf("Creating base schema %s...", mainSchemaName)
	err := storage.CreateBaseSchema()
	if err != nil {
		log.Panicf("Error on create schema. Code: %v", err)
	}
	log.Printf("Schema %s created successfully", mainSchemaName)
}

func RemoveBaseSchema(storage *storage.Storage, mainSchemaName string) {
	log.Printf("Removing base schema %s...", mainSchemaName)
	schemaExists, err := storage.CheckSchemaExists(mainSchemaName)
	if err != nil {
		log.Panicf("Error on check schema exists. Code: %v", err)
	}
	if !schemaExists {
		log.Printf("Schema %s does not exist. Nothing to remove.", mainSchemaName)
		return
	}
	err = storage.DeleteSchema(mainSchemaName)
	if err != nil {
		log.Panicf("Error on delete schema. Code: %v", err)
	}
	log.Printf("Schema %s removed successfully", mainSchemaName)
}

// TODO: Remove this function
func RemoveAllTenantSchemas(storage *storage.Storage) {
	tenantSchemas, err := storage.GetAllTenantSchemas()
	if err != nil {
		log.Panicf("Error on get all tenant schemas. Code: %v", err)
	}

	for _, schema := range tenantSchemas {
		err = storage.DeleteSchema(schema)
		if err != nil {
			log.Panicf("Error on delete schema. Code: %v", err)
		}
		log.Printf("Schema %s deleted successfully", schema)
	}
}

// TODO: Delete
func RemoveAllTenantSecretFolders(storage *storage.Storage) {
	folders, err := storage.SecretsStorage.GetAllFoldersInPath("/")
	if err != nil {
		log.Printf("Error listing folders: %v", err)
		return
	}

	log.Printf("Found %d folders to delete", len(folders))
	for _, folder := range folders {
		err = storage.SecretsStorage.DeleteFolder(folder.ID, "/")
		if err != nil {
			log.Printf("Error deleting folder %s: %v", folder.Name, err)
			continue
		}
		log.Printf("Folder %s deleted successfully", folder.Name)
	}
}
