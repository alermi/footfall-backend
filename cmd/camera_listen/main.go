package main

import (
	"context"
	"go-listen/internal/auth"
	"go-listen/internal/config"
	"go-listen/internal/httpserver"
	"go-listen/internal/rssdkwrapper"
	"go-listen/internal/storage"
	"log/slog"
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
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	appConfig, err := config.LoadAppConfig()
	if err != nil {
		slog.Error("Failed to load app config", "error", err)
		os.Exit(1)
	}

	authConfig, err := config.LoadAuthConfig()
	if err != nil {
		slog.Error("Failed to load auth config", "error", err)
		os.Exit(1)
	}

	ctx := context.Background()
	authServiceConfig := auth.AuthServiceConfig{
		SystemAdminOrganizationID: authConfig.SystemAdminOrganizationID,
		ClerkSecretKey:            authConfig.ClerkSecretKey,
	}

	authService, err := auth.NewClerkAuthService(authServiceConfig)
	if err != nil {
		slog.Error("Error initializing auth service", "error", err)
		os.Exit(1)
	}

	infisicalConfig, err := config.LoadInfisicalConfig()
	if err != nil {
		slog.Error("Failed to load infisical config", "error", err)
		os.Exit(1)
	}

	dbConfig, err := config.LoadDatabaseConfig()
	if err != nil {
		slog.Error("Failed to load database config", "error", err)
		os.Exit(1)
	}

	tenantManager, err := storage.NewTenantManager(ctx, constants.BASE_SCHEMA_NAME, dbConfig, infisicalConfig, appConfig.DevMode)
	if err != nil {
		slog.Error("error on tenant manager initialization", "error", err)
		os.Exit(1)
	}

	if err := tenantManager.ConnectToExistingTenants(); err != nil {
		slog.Error("Could not connect to existing tenants", "error", err)
		os.Exit(1)
	}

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

	mux := httpserver.NewServer(deviceCommunicator, authService, tenantManager, appConfig.AllowedOrigins)
	slog.Info("Listening on port 3001")
	err = http.ListenAndServe(":3001", mux)
	if err != nil {
		slog.Error("Error on server listen", "error", err)
	}
}

//TODO: Continue the implementation of https://grafana.com/blog/2024/02/09/how-i-write-http-services-in-go-after-13-years/
