package main

import (
	"go-listen/internal/auth"
	"go-listen/internal/devutils"
	"go-listen/internal/httpserver"
	"go-listen/internal/rssdkwrapper"
	"go-listen/internal/storage"
	"go-listen/internal/tenantmanager"
	"log"
	"net/http"

	"cloud.google.com/go/civil"
)

// TODO: Remove
var StartDate = civil.Date{Year: 2025, Month: 04, Day: 11}

// var EndDate = civil.Date{Year: 2024, Month: 11, Day: 11}
var EndDate = civil.Date{Year: 2025, Month: 05, Day: 11}

func main() {
	authService := auth.NewClerkAuthService()
	if err := authService.Initialize(); err != nil {
		log.Panicf("Error initializing auth service: %v", err)
	}

	mainSchemaName := "public"

	storage, err := storage.NewStorage(mainSchemaName)
	if err != nil {
		log.Panicf("Error on storage initialization. Code: %v", err)
	}

	//TODO: Remove
	devutils.RemoveBaseSchema(storage, mainSchemaName)
	devutils.CreateBaseSchema(storage, mainSchemaName)
	storage.MigrateBaseSchema()
	//TODO: Remove
	devutils.RemoveAllTenantSchemas(storage)
	devutils.RemoveAllTenantSecretFolders(storage)
	devutils.SeedTenants(storage, storage.SecretsStorage)

	tenantmanager.ConnectToExistingTenants(storage)

	deviceCommunicator := &rssdkwrapper.SDKWrapper{}
	if err := deviceCommunicator.Init(); err != nil {
		//TODO: Handle this panic
		log.Panicf("Error on init SDK. Code: %v", err)
	}

	// tenantConnections := storage.GetAllTenantConnections()
	// for _, tenantConnection := range tenantConnections {
	// 	cameras, err := tenantConnection.GetAllCameras()
	// 	if err != nil {
	// 		log.Panicf("Error on get all cameras. Code: %v", err)
	// 	}

	// 	for _, camera := range cameras {
	// 		log.Printf("Camera: %v", camera)
	// 		cameraHandler := camerahandler.NewCameraHandler(camera, deviceCommunicator)
	// 		activitymanager := activitymanager.NewActivityManager(tenantConnection)
	// 		//TODO: Also fetch other types of crossing
	// 		err := activitymanager.FetchMissingCCActivity(*cameraHandler, StartDate, EndDate, "Person")
	// 		if err != nil {
	// 			log.Println("Error on fetch missing activity data:", err)
	// 		}
	// 	}

	// }

	mux := httpserver.NewServer(storage, deviceCommunicator, authService)
	log.Println("Listening on port 3001")
	http.ListenAndServe(":3001", mux)
}

//TODO: Continue the implementation of https://grafana.com/blog/2024/02/09/how-i-write-http-services-in-go-after-13-years/
