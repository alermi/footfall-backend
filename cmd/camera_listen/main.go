package main

import (
	"context"
	"go-listen/internal/auth"
	"go-listen/internal/httpserver"
	"go-listen/internal/rssdkwrapper"
	"go-listen/internal/storage"
	"log/slog"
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
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	systemAdminOrgId, found := os.LookupEnv("SYSTEM_ADMIN_ORG_ID")
	if !found {
		slog.Error("SYSTEM_ADMIN_ORG_ID not found")
		os.Exit(1)
	}

	clerkSecretKey, found := os.LookupEnv("CLERK_SECRET_KEY")
	if !found {
		slog.Error("CLERK_SECRET_KEY not found")
		os.Exit(1)
	}

	ctx := context.Background()
	authConfig := auth.AuthServiceConfig{
		SystemAdminOrganizationID: systemAdminOrgId,
		ClerkSecretKey:            clerkSecretKey,
	}

	authService, err := auth.NewClerkAuthService(authConfig)
	if err != nil {
		slog.Error("Error initializing auth service", "error", err)
		os.Exit(1)
	}
	infisicalUrl, found := os.LookupEnv("INFISICAL_URL")
	if !found {
		slog.Error("INFISICAL_URL not found")
		os.Exit(1)
	}
	machineClientId, found := os.LookupEnv("INFISICAL_MACHINE_CLIENT_ID")
	if !found {
		slog.Error("INFISICAL_MACHINE_CLIENT_ID not found")
		os.Exit(1)
	}
	machineClientSecret, found := os.LookupEnv("INFISICAL_MACHINE_CLIENT_SECRET")
	if !found {
		slog.Error("INFISICAL_MACHINE_CLIENT_SECRET not found")
		os.Exit(1)
	}
	infisicalEnvironment, found := os.LookupEnv("INFISICAL_ENVIRONMENT")
	if !found {
		slog.Error("INFISICAL_ENVIRONMENT not found")
		os.Exit(1)
	}
	infisicalProjectId, found := os.LookupEnv("INFISICAL_PROJECT_ID")
	if !found {
		slog.Error("INFISICAL_PROJECT_ID not found")
		os.Exit(1)
	}
	dsn, found := os.LookupEnv("GORM_DSN")
	if !found {
		slog.Error("GORM_DSN not found")
		os.Exit(1)
	}
	tenantManager, err := storage.NewTenantManager(ctx, constants.BASE_SCHEMA_NAME, dsn, infisicalUrl, machineClientId, machineClientSecret, infisicalEnvironment, infisicalProjectId)
	if err != nil {
		slog.Error("Error on tenant manager initialization", "error", err)
		os.Exit(1)
	}

	tenantManager.ConnectToExistingTenants()

	deviceCommunicator := &rssdkwrapper.SDKWrapper{}
	if err := deviceCommunicator.Init(); err != nil {
		//TODO: Handle this panic
		slog.Error("Error on init SDK", "error", err)
		os.Exit(1)
	}

	// tenantConnections := storage.GetAllTenantConnections()
	// for _, tenantConnection := range tenantConnections {
	// 	cameras, err := tenantConnection.GetAllCameras()
	// 	if err != nil {
	// 		log.Panicf("Error on get all cameras. Code: %v", err)
	// 	}
	//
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
	//
	// }
	allowedOriginsEnv, found := os.LookupEnv("ALLOWED_ORIGINS")
	if !found {
		slog.Error("ALLOWED_ORIGINS not found")
		os.Exit(1)
	}
	allowedOrigins := strings.Split(allowedOriginsEnv, ",")

	if allowedOrigins == nil {
		slog.Error("Allowed origins could not be parsed")
		os.Exit(1)
	}
	mux := httpserver.NewServer(deviceCommunicator, authService, tenantManager, allowedOrigins)
	slog.Info("Listening on port 3001")
	http.ListenAndServe(":3001", mux)
}

//TODO: Continue the implementation of https://grafana.com/blog/2024/02/09/how-i-write-http-services-in-go-after-13-years/
