package main

import (
	"go-listen/internal/models"
	"go-listen/internal/storage"
	"log"
	"os"
)

func main() {
	log.Println("Seeding database...")
	db, err := storage.ConnectDB()
	if err != nil {
		panic(err)
	}

	id1, _ := os.LookupEnv("TEST_P2P_ID_1")
	id2, _ := os.LookupEnv("TEST_P2P_ID_2")

	//Delete all cameras and create new ones
	db.Delete(&models.Camera{}, "deleted_at IS NULL")
	db.Create(&models.Camera{
		P2pId: id1,
	})
	db.Create(&models.Camera{
		P2pId: id2,
	})
	log.Println("Database seeded successfully.")
}
