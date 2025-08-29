package httpserver

import (
	"fmt"
	"go-listen/internal/auth"
	"go-listen/internal/devutils"
	"go-listen/internal/models"
	"go-listen/internal/rssdkwrapper"
	"go-listen/internal/storage"
	"go-listen/internal/tenantmanager"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"cloud.google.com/go/civil"
)

func TestHandleFetchMissingDatesConcurrencyDifferentCameras(t *testing.T) {
	authService := auth.NewMockAuthService()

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

	handler := fetchMissingCameraCCActivityHandler(storage, deviceCommunicator, authService)
	server := httptest.NewServer(handler)
	defer server.Close()

	tenants, err := storage.GetAllTenants()
	if err != nil {
		log.Panicf("Error on get all tenants: %v", err)
	}

	det := string(models.DetectionTypePerson)
	requestBody1 := fmt.Sprintf(`{
		"tenant_id": "%s",
		"camera_id": 1,
		"start_date": "2025-01-01",
		"end_date": "2025-02-01",
		"detection_type": "%s"
	}`, tenants[0].ID.String(), det)
	requestBody2 := fmt.Sprintf(`{
		"tenant_id": "%s",
		"camera_id": 1,
		"start_date": "2025-02-01",
		"end_date": "2025-03-01",
		"detection_type": "%s"
	}`, tenants[1].ID.String(), det)

	var wg sync.WaitGroup
	wg.Add(2)
	var err1, err2 error

	// Send first request
	go func() {
		defer wg.Done()
		resp1, e := http.Post(server.URL, "application/json", strings.NewReader(requestBody1))
		if e != nil {
			err1 = e
			return
		}
		defer resp1.Body.Close()
	}()

	// Send second request
	go func() {
		defer wg.Done()
		resp2, e := http.Post(server.URL, "application/json", strings.NewReader(requestBody2))
		if e != nil {
			err2 = e
			return
		}
		defer resp2.Body.Close()
	}()

	// Wait for both requests to complete
	wg.Wait()

	// Check for errors
	if err1 != nil {
		t.Fatalf("Failed to send first POST request: %v", err1)
	}
	if err2 != nil {
		t.Fatalf("Failed to send second POST request: %v", err2)
	}

	// Verify dates stored for tenant 1 (2025-01-01 inclusive to 2025-02-01 exclusive)
	{
		tenantID := tenants[0].ID
		tenantConn, err := storage.GetTenantConnection(tenantID)
		if err != nil {
			t.Fatalf("tenant 1 connection error: %v", err)
		}
		camera, err := tenantConn.GetCameraById(1)
		if err != nil {
			t.Fatalf("tenant 1 camera fetch error: %v", err)
		}
		startDate, _ := civil.ParseDate("2025-01-01")
		endDate, _ := civil.ParseDate("2025-02-01")
		for _, crossType := range []models.CrossType{models.CrossTypeIn, models.CrossTypeOut} {
			counts, err := tenantConn.GetCameraDailyCrossCountsInRange(camera, startDate, endDate, crossType, models.DetectionTypePerson)
			if err != nil {
				t.Fatalf("tenant 1 range query error (%s): %v", crossType, err)
			}
			if len(counts) == 0 {
				t.Fatalf("tenant 1 expected stored counts for %s, found none", crossType)
			}
			for _, c := range counts {
				if c.Date.Compare(startDate) == -1 || c.Date.Compare(endDate) != -1 {
					t.Fatalf("tenant 1 stored date out of range for %s: %v", crossType, c.Date)
				}
			}
		}
	}

	// Verify dates stored for tenant 2 (2025-02-01 inclusive to 2025-03-01 exclusive)
	{
		tenantID := tenants[1].ID
		tenantConn, err := storage.GetTenantConnection(tenantID)
		if err != nil {
			t.Fatalf("tenant 2 connection error: %v", err)
		}
		camera, err := tenantConn.GetCameraById(1)
		if err != nil {
			t.Fatalf("tenant 2 camera fetch error: %v", err)
		}
		startDate, _ := civil.ParseDate("2025-02-01")
		endDate, _ := civil.ParseDate("2025-03-01")
		for _, crossType := range []models.CrossType{models.CrossTypeIn, models.CrossTypeOut} {
			counts, err := tenantConn.GetCameraDailyCrossCountsInRange(camera, startDate, endDate, crossType, models.DetectionTypePerson)
			if err != nil {
				t.Fatalf("tenant 2 range query error (%s): %v", crossType, err)
			}
			if len(counts) == 0 {
				t.Fatalf("tenant 2 expected stored counts for %s, found none", crossType)
			}
			for _, c := range counts {
				if c.Date.Compare(startDate) == -1 || c.Date.Compare(endDate) != -1 {
					t.Fatalf("tenant 2 stored date out of range for %s: %v", crossType, c.Date)
				}
			}
		}
	}
}

// //TODO: Add test for fetching from the same camera at the same time
