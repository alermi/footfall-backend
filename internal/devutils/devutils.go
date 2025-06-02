package devutils

import (
	"go-listen/internal/storage"
	"go-listen/internal/tenantmodels"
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

	tenant1, err := storage.CreateTenant("Tenant 1")
	if err != nil {
		log.Println("Error on create tenant: ", err)
		return
	}

	tenant2, err := storage.CreateTenant("Tenant 2")
	if err != nil {
		log.Println("Error on create tenant: ", err)
		return
	}

	tenantId1 := tenant1.ID.String()
	tenantId2 := tenant2.ID.String()

	storage.SetClerkOrgID(tenantId1, org1ID)
	storage.SetClerkOrgID(tenantId2, org2ID)

	err = storage.CreateSchemaForTenant(tenantId1)
	if err != nil {
		log.Println("Error on create schema: ", err)
		return
	}
	log.Println("Schema created: ", tenantId1)
	tenant1Storage, err := storage.AddTenantConnection(tenantId1)
	if err != nil {
		log.Println("Error on add org connection: ", err)
		return
	}
	//TODO: Remove this
	err = tenant1Storage.MigrateDB()
	if err != nil {
		log.Println("Error on migrate DB: ", err)
		return
	}

	err = storage.CreateSchemaForTenant(tenantId2)
	if err != nil {
		log.Println("Error on create schema: ", err)
		return
	}
	log.Println("Schema created: ", tenantId2)
	tenant2Storage, err := storage.AddTenantConnection(tenantId2)
	if err != nil {
		log.Println("Error on add org connection: ", err)
		return
	}
	//TODO: Remove this
	err = tenant2Storage.MigrateDB()
	if err != nil {
		log.Println("Error on migrate DB: ", err)
		return
	}

	port1IntValue, _ := strconv.Atoi(port1)
	port2IntValue, _ := strconv.Atoi(port2)

	org1Grouping1 := &tenantmodels.CameraGrouping{
		Name: "Org 1 Building 1",
	}
	org2Grouping1 := &tenantmodels.CameraGrouping{
		Name: "Org 2 Building 1",
	}

	tenant1Storage.InsertCameraGrouping(org1Grouping1)

	tenant2Storage.InsertCameraGrouping(org2Grouping1)

	tenant1Storage.InsertCamera(&tenantmodels.Camera{
		P2pId:            id1,
		Port:             port1IntValue,
		CameraGroupingId: org1Grouping1.ID,
		DdnsIdServerAddr: "",
		P2pType:          "tutk",
		OemType:          "default",
		Protocol:         "https",
	})

	tenant2Storage.InsertCamera(&tenantmodels.Camera{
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

	if err := storage.SecretsStorage.ClearCameraCredentials(); err != nil {
		log.Println("Error while clearing vault:", err)
	}
	if err := storage.SecretsStorage.StoreCameraCredentials(id1, username1, password1); err != nil {
		log.Println("Error while seeding vault:", err)
	}
	if err := storage.SecretsStorage.StoreCameraCredentials(id2, username2, password2); err != nil {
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
