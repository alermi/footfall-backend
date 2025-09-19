package main

import (
	"context"
	"go-listen/internal/auth"
	"go-listen/internal/httpserver"
	"go-listen/internal/rssdkwrapper"
	"go-listen/internal/storage"
	"go-listen/internal/tenantmanager"
	"log"
	"net/http"
	"os"

	"go-listen/internal/constants"

	"cloud.google.com/go/civil"
)

// TODO: Remove
var StartDate = civil.Date{Year: 2025, Month: 04, Day: 11}

// var EndDate = civil.Date{Year: 2024, Month: 11, Day: 11}
var EndDate = civil.Date{Year: 2025, Month: 05, Day: 11}

func main() {
	systemAdminOrgId, _ := os.LookupEnv("SYSTEM_ADMIN_ORG_ID")
	ctx := context.Background()
	authService := auth.NewClerkAuthService(systemAdminOrgId)
	if err := authService.Initialize(); err != nil {
		log.Fatalf("Error initializing auth service: %v", err)
	}
	infisicalUrl, _ := os.LookupEnv("INFISICAL_URL")
	machineClientId, _ := os.LookupEnv("INFISICAL_MACHINE_CLIENT_ID")
	machineClientSecret, _ := os.LookupEnv("INFISICAL_MACHINE_CLIENT_SECRET")
	infisicalEnvironment, _ := os.LookupEnv("INFISICAL_ENVIRONMENT")
	infisicalProjectId, _ := os.LookupEnv("INFISICAL_PROJECT_ID")
	dsn, _ := os.LookupEnv("GORM_DSN")
	storage, err := storage.NewStorage(ctx, constants.BASE_SCHEMA_NAME, dsn, infisicalUrl, machineClientId, machineClientSecret, infisicalEnvironment, infisicalProjectId)
	if err != nil {
		log.Fatalf("Error on storage initialization. Code: %v", err)
	}
	tenantManager := tenantmanager.NewManager(storage, storage.SecretsStorage)

	tenantManager.ConnectToExistingTenants()

	deviceCommunicator := &rssdkwrapper.SDKWrapper{}
	if err := deviceCommunicator.Init(); err != nil {
		//TODO: Handle this panic
		log.Fatalf("Error on init SDK. Code: %v", err)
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

	mux := httpserver.NewServer(storage, deviceCommunicator, authService, tenantManager)
	log.Println("Listening on port 3001")
	http.ListenAndServe(":3001", mux)
}

//TODO: Continue the implementation of https://grafana.com/blog/2024/02/09/how-i-write-http-services-in-go-after-13-years/
