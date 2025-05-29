package main

import (
	"go-listen/internal/activitymanager"
	"go-listen/internal/auth"
	"go-listen/internal/camerahandler"
	"go-listen/internal/devutils"
	"go-listen/internal/httpserver"
	"go-listen/internal/rssdkwrapper"
	"go-listen/internal/storage"
	"log"
	"net/http"

	"cloud.google.com/go/civil"
)

// TODO: Remove
var StartDate = civil.Date{Year: 2025, Month: 04, Day: 11}

// var EndDate = civil.Date{Year: 2024, Month: 11, Day: 11}
var EndDate = civil.Date{Year: 2025, Month: 05, Day: 11}

func main() {
	auth.Initialize()

	mainSchemaName := "public"

	storage, err := storage.NewStorage(mainSchemaName)
	if err != nil {
		log.Panicf("Error on connect to DB. Code: %v", err)
	}

	//TODO: Remove
	devutils.RemoveBaseSchema(storage, mainSchemaName)
	devutils.CreateBaseSchema(storage, mainSchemaName)
	storage.MigrateBaseSchema()
	//TODO: Remove
	devutils.RemoveAllTenantSchemas(storage)
	devutils.SeedTenants(storage, storage.SecretsStorage)

	//TODO:Remove
	tenants, err := storage.GetAllTenants()
	if err != nil {
		log.Panicf("Error on get all tenant ids. Code: %v", err)
	}
	log.Printf("Tenants: %v", tenants)
	//TODO:Remove
	for _, tenant := range tenants {
		id := tenant.ID
		_, err := storage.AddTenantConnection(id.String())
		if err != nil {
			log.Println("WARNING: Error on add tenant connection. Code: %v", err)
			continue
		}
	}
	deviceCommunicator := rssdkwrapper.SDKWrapper{}
	if err := deviceCommunicator.Init(); err != nil {
		//TODO: Handle this panic
		log.Panicf("Error on init SDK. Code: %v", err)
	}

	tenantConnections := storage.GetAllTenantConnections()
	for _, tenantConnection := range tenantConnections {
		cameras, err := tenantConnection.GetAllCameras()
		if err != nil {
			log.Panicf("Error on get all cameras. Code: %v", err)
		}

		for _, camera := range cameras {
			log.Printf("Camera: %v", camera)
			cameraHandler := camerahandler.NewCameraHandler(camera, &deviceCommunicator)
			activitymanager := activitymanager.NewActivityManager(tenantConnection, storage.SecretsStorage)
			//TODO: Also fetch other types of crossing
			activitymanager.FetchMissingCCActivity(*cameraHandler, StartDate, EndDate, "Person")
		}

	}
	if err := deviceCommunicator.Uninit(); err != nil {
		log.Println("Error on uninit SDK. Code: %v", err)
	}

	mux := httpserver.NewServer(storage)
	log.Println("Listening on port 3001")
	http.ListenAndServe(":3001", mux)
}
