package devutils

import (
	"go-listen/internal/models"
	"go-listen/internal/storage"
	"log"
	"os"
	"strconv"
)

func Seed(storage *storage.Storage) {
	log.Println("Seeding database...")

	id1, _ := os.LookupEnv("TEST_P2P_ID_1")
	username1, _ := os.LookupEnv("TEST_USERNAME_1")
	password1, _ := os.LookupEnv("TEST_PASSWORD_1")
	port1, _ := os.LookupEnv("TEST_PORT_1")
	id2, _ := os.LookupEnv("TEST_P2P_ID_2")
	username2, _ := os.LookupEnv("TEST_USERNAME_2")
	password2, _ := os.LookupEnv("TEST_PASSWORD_2")
	port2, _ := os.LookupEnv("TEST_PORT_2")

	//Delete all cameras and create new ones
	storage.ClearDB()

	port1IntValue, _ := strconv.Atoi(port1)
	port2IntValue, _ := strconv.Atoi(port2)
	storage.InsertCamera(&models.Camera{
		P2pId: id1,
		Port:  port1IntValue,
	})

	storage.InsertCamera(&models.Camera{
		P2pId: id2,
		Port:  port2IntValue,
	})
	log.Println("Database seeded successfully.")
	log.Println("Seeding vault...")

if err := storage.ClearCameraCredentials(); err != nil {
		log.Println("Error while clearing vault:", err)
	}
	if err := storage.StoreCameraCredentials(id1, username1, password1); err != nil {
		log.Println("Error while seeding vault:", err)
	}
	if err := storage.StoreCameraCredentials(id2, username2, password2); err != nil {
		log.Println("Error while seeding vault:", err)
	}

	log.Println("Vault seeded successfully.")
}
