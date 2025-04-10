package main

import (
	"go-listen/internal/models"
	"go-listen/internal/storage"
	"os"
)

func main() {
	db, err := storage.ConnectDB()
	if err != nil {
		panic(err)
	}

	id1, _ := os.LookupEnv("TEST_P2P_ID_1")
	id2, _ := os.LookupEnv("TEST_P2P_ID_2")

	db.Create(&models.Camera{
		P2pId: id1,
	})
	db.Create(&models.Camera{
		P2pId: id2,
	})

}
