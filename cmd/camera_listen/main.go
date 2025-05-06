package main

import (
	"go-listen/internal/activitymanager"
	"go-listen/internal/camerahandler"
	"go-listen/internal/devutils"
	"go-listen/internal/rssdkwrapper"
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

	deviceCommunicator := rssdkwrapper.SDKWrapper{}
	if err := deviceCommunicator.Init(); err != nil {
		//TODO: Handle this panic
		log.Panicf("Error on init SDK. Code: %v", err)
	}

	startDate := civil.Date{Year: 2024, Month: 11, Day: 9}
	endDate := civil.Date{Year: 2024, Month: 11, Day: 11}
	cameras, err := storage.GetAllCameras()
	if err != nil {
		log.Panicf("Error on get all cameras. Code: %v", err)
	}

	for _, camera := range cameras {
		log.Printf("Camera: %v", camera)
		cameraHandler := camerahandler.NewCameraHandler(camera, &deviceCommunicator)
		activitymanager := activitymanager.NewActivityManager(storage)
		//TODO: Also fetch other types of crossing
		activitymanager.FetchMissingCCActivity(*cameraHandler, startDate, endDate, "Person")
	}

	// TODO: Find out how to defer this until all the fetch calls are complete
	if err := deviceCommunicator.Uninit(); err != nil {
		log.Panicf("Error on uninit SDK. Code: %v", err)
	}
}
