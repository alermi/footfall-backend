package main

import (
	"context"
	"go-listen/internal/auth"
	"go-listen/internal/httpserver"
	"go-listen/internal/rssdkwrapper"
	"go-listen/internal/storage"
	"log"
	"net/http"
	"os"
	"strings"

	"go-listen/internal/constants"

	"cloud.google.com/go/civil"
)

// TODO: Remove
var StartDate = civil.Date{Year: 2025, Month: 04, Day: 11}

// var EndDate = civil.Date{Year: 2024, Month: 11, Day: 11}
var EndDate = civil.Date{Year: 2025, Month: 05, Day: 11}

func main() {
	systemAdminOrgId, found := os.LookupEnv("SYSTEM_ADMIN_ORG_ID")
	if !found {
		log.Fatalf("SYSTEM_ADMIN_ORG_ID not found")
	}

	clerkSecretKey, found := os.LookupEnv("CLERK_SECRET_KEY")
	if !found {
		log.Fatalf("CLERK_SECRET_KEY not found")
	}

	ctx := context.Background()
	authConfig := auth.AuthServiceConfig{
		SystemAdminOrganizationID: systemAdminOrgId,
		ClerkSecretKey:            clerkSecretKey,
	}

	authService, err := auth.NewClerkAuthService(authConfig)
	if err != nil {
		log.Fatalf("Error initializing auth service: %v", err)
	}
	infisicalUrl, found := os.LookupEnv("INFISICAL_URL")
	if !found {
		log.Fatalf("INFISICAL_URL not found")
	}
	machineClientId, found := os.LookupEnv("INFISICAL_MACHINE_CLIENT_ID")
	if !found {
		log.Fatalf("INFISICAL_MACHINE_CLIENT_ID not found")
	}
	machineClientSecret, found := os.LookupEnv("INFISICAL_MACHINE_CLIENT_SECRET")
	if !found {
		log.Fatalf("INFISICAL_MACHINE_CLIENT_SECRET not found")
	}
	infisicalEnvironment, found := os.LookupEnv("INFISICAL_ENVIRONMENT")
	if !found {
		log.Fatalf("INFISICAL_ENVIRONMENT not found")
	}
	infisicalProjectId, found := os.LookupEnv("INFISICAL_PROJECT_ID")
	if !found {
		log.Fatalf("INFISICAL_PROJECT_ID not found")
	}
	dsn, found := os.LookupEnv("GORM_DSN")
	if !found {
		log.Fatalf("GORM_DSN not found")
	}
	tenantManager, err := storage.NewTenantManager(ctx, constants.BASE_SCHEMA_NAME, dsn, infisicalUrl, machineClientId, machineClientSecret, infisicalEnvironment, infisicalProjectId)
	if err != nil {
		log.Fatalf("Error on tenant manager initialization. Code: %v", err)
	}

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
	allowedOriginsEnv, found := os.LookupEnv("ALLOWED_ORIGINS")
	if !found {
		log.Fatal("ALLOWED_ORIGINS not found")
	}
	allowedOrigins := strings.Split(allowedOriginsEnv, ",")

	if allowedOrigins == nil {
		log.Fatal("Allowed origins could not be parsed")
	}
	mux := httpserver.NewServer(deviceCommunicator, authService, tenantManager, allowedOrigins)
	log.Println("Listening on port 3001")
	http.ListenAndServe(":3001", mux)
}

//TODO: Continue the implementation of https://grafana.com/blog/2024/02/09/how-i-write-http-services-in-go-after-13-years/
