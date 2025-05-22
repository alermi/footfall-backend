package devutils

import (
	"go-listen/internal/auth"
	"go-listen/internal/storage"
	"go-listen/internal/tenantmodels"
	"log"
	"os"
	"strconv"
)

func Seed(storage *storage.Storage, secretsStorage *storage.SecretsStorage) {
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

	//TODO: Remove this
	//Delete all orgs
	ids, err := auth.GetAllOrganizationIDs()
	if err != nil {
		log.Println("Error on get all organization ids: ", err)
		return
	}

	//TODO: Remove this
	for _, id := range ids {
		//Delete existing schema
		err := storage.DeleteSchema(id)
		if err != nil {
			log.Println("Error on clear schema: ", err)
		} else {
			log.Println("Schema deleted: ", id)
		}
		//Create new schema
		err = storage.CreateSchema(id)
		if err != nil {
			log.Println("Error on create schema: ", err)
		} else {
			log.Println("Schema created: ", id)

		}
		orgStorage, err := storage.AddOrgConnection(id)
		if err != nil {
			log.Println("Error on add org connection: ", err)
			continue
		}
		//TODO: Remove this
		err = orgStorage.MigrateDB()
		if err != nil {
			log.Println("Error on migrate DB: ", err)
			continue
		}

	}

	org1Storage, err := storage.GetOrgConnection(org1ID)
	if err != nil {
		log.Println("Error on get org connection: ", err)
		return
	}
	org2Storage, err := storage.GetOrgConnection(org2ID)
	if err != nil {
		log.Println("Error on get org connection: ", err)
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

	org1Storage.InsertCameraGrouping(org1Grouping1)

	org2Storage.InsertCameraGrouping(org2Grouping1)

	org1Storage.InsertCamera(&tenantmodels.Camera{
		P2pId:            id1,
		Port:             port1IntValue,
		CameraGroupingId: org1Grouping1.ID,
	})

	org2Storage.InsertCamera(&tenantmodels.Camera{
		P2pId:            id2,
		Port:             port2IntValue,
		CameraGroupingId: org2Grouping1.ID,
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
	storage.RemoveAllOrgConnections()
	log.Println("Org connections removed.")
}
