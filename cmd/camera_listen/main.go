package main

import (
	"go-listen/internal/devicehandler"
	"go-listen/internal/devutils"
	"go-listen/internal/storage"
	"log"

	"cloud.google.com/go/civil"
)

func main() {

	storage, err := storage.NewStorage()
	if err != nil {
		log.Panicf("Error on connect to DB. Code: %v", err)
	}

	//TODO: Remove
	storage.MigrateDB()
	//TODO:Remove
	devutils.Seed(storage)

	if err := devicehandler.Init(); err != nil {
		//TODO: Handle this panic
		log.Panicf("Error on init SDK. Code: %v", err)
	}

	dates := []civil.Date{{Year: 2024, Month: 11, Day: 9}, {Year: 2024, Month: 11, Day: 10}, {Year: 2024, Month: 11, Day: 11}}

	cameras, err := storage.GetAllCameras()
	if err != nil {
		log.Panicf("Error on get all cameras. Code: %v", err)
	}

	for _, camera := range cameras {
		log.Printf("Camera: %v", camera)

		username, password, err := storage.GetCameraCredentials(camera.P2pId)
		if err != nil {
			log.Printf("Error on get camera credentials. Code: %v, id:%s", err, camera.P2pId)
			continue
		}
		if err := devicehandler.TriggerCrossCountingDataFetch(camera, username, password, dates, "Person", storage); err != nil {
			log.Printf("Error on fetch device data. Code: %v, id:%s", err, camera.P2pId)
		}
	}

	// TODO: Find out how to defer this until all the fetch calls are complete
	if err := devicehandler.Uninit(); err != nil {
		log.Panicf("Error on uninit SDK. Code: %v", err)
	}
}
