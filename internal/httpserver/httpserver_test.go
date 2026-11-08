package httpserver

import (
	"context"
	"fmt"
	"github.com/alermi/footfall-backend/internal/auth"
	"github.com/alermi/footfall-backend/internal/cameraproxy"
	"github.com/alermi/footfall-backend/internal/camerastatus"
	"github.com/alermi/footfall-backend/internal/config"
	"github.com/alermi/footfall-backend/internal/constants"
	"github.com/alermi/footfall-backend/internal/devutils"
	"github.com/alermi/footfall-backend/internal/models"
	"github.com/alermi/footfall-backend/internal/service"
	"github.com/alermi/footfall-backend/internal/storage"
	"github.com/alermi/footfall-backend/internal/testutils"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"cloud.google.com/go/civil"
)

func TestHandleFetchMissingDatesConcurrencyDifferentCameras(t *testing.T) {
	fixture1 := testutils.RequireCamera(t, 1)
	fixture2 := testutils.RequireCamera(t, 2)

	ctx := context.Background()
	authService := auth.NewMockAuthService()

	activityFetcher := &cameraproxy.CameraSubprocessProxy{}

	testStorageLayer, err := storage.BootstrapStorageLayerFromEnv(ctx)
	if err != nil {
		t.Fatalf("Error on bootstrap test storage layer: %v", err)
	}

	defer testStorageLayer.Close()

	testServiceLayer, err := service.BootstrapServiceLayer(ctx, service.ServiceDependencies{
		AuthService:                authService,
		BaseStore:                  testStorageLayer.BaseStore,
		TenantManagementRepository: testStorageLayer.TenantManagementRepository,
		TenantManagementStore:      testStorageLayer.TenantManagementStore,
		SecretsStorage:             testStorageLayer.SecretsStorage,
		SchemaManager:              testStorageLayer.SchemaManager,
		TenantRepository:           testStorageLayer.TenantRepository,
		TenantStore:                testStorageLayer.TenantStore,
		ActivityFetcher:            activityFetcher,
		CameraStatusMapProvider:    camerastatus.NewCameraStatusMap,
	})

	if err != nil {
		t.Fatalf("Error on bootstrap test service layer: %v", err)
	}

	// The mock auth service never reaches Clerk, so these only have to be distinct:
	// idx_clerk_org_id allows one tenant per organization.
	seedConfig := config.SeedConfig{Tenants: []config.TenantSeed{
		{ClerkOrgID: "org_test_1", Camera: fixture1},
		{ClerkOrgID: "org_test_2", Camera: fixture2},
	}}
	if err := devutils.SeedTenants(ctx, testServiceLayer.TenantManagementService, testServiceLayer.TenantServiceFactory, seedConfig); err != nil {
		t.Fatalf("Error on seed tenants: %v", err)
	}

	// GetAllTenants has no defined order, so look each tenant up by its organization
	// to keep it paired with its camera and the date range requested for it below.
	tenants := make([]*models.Tenant, len(seedConfig.Tenants))
	clerkOrgIDs := make([]string, len(seedConfig.Tenants))
	for i, tenantSeed := range seedConfig.Tenants {
		tenants[i], err = testServiceLayer.TenantManagementService.GetTenantByClerkOrgID(ctx, tenantSeed.ClerkOrgID)
		if err != nil {
			t.Fatalf("Error on get seeded tenant %d: %v", i+1, err)
		}
		clerkOrgIDs[i] = tenantSeed.ClerkOrgID
	}
	// One mock user sends the requests for both tenants, so it belongs to both organizations.
	authService.BuildUserAuthInformationFromRequestContextFunc = func(ctx context.Context) (*auth.UserAuthInformation, error) {
		return &auth.UserAuthInformation{ClerkUserID: "", IsSystemAdmin: false, ClerkOrganizationIDs: clerkOrgIDs}, nil
	}
	server := httptest.NewServer(NewServer(authService, testServiceLayer.TenantManagementService, testServiceLayer.TenantServiceFactory, testServiceLayer.CameraActivityServiceFactory, []string{}))
	defer server.Close()

	det := string(models.DetectionTypePerson)
	requestBody1 := fmt.Sprintf(`{
		"camera_id": 1,
		"start_date": "2025-01-01",
		"end_date": "2025-02-01",
		"detection_type": "%s"
	}`, det)
	requestBody2 := fmt.Sprintf(`{
		"camera_id": 1,
		"start_date": "2025-02-01",
		"end_date": "2025-03-01",
		"detection_type": "%s"
	}`, det)

	var wg sync.WaitGroup
	wg.Add(2)
	var err1, err2 error

	// Send first request
	go func() {
		defer wg.Done()
		resp1, e := testutils.SendRequestToServer(server, http.MethodPost, "/fetch_missing_cc_activity", requestBody1, tenants[0].ID)
		if e != nil {
			err1 = e
			return
		}
		defer resp1.Body.Close()
	}()

	// Send second request
	go func() {
		defer wg.Done()
		resp2, e := testutils.SendRequestToServer(server, http.MethodPost, "/fetch_missing_cc_activity", requestBody2, tenants[1].ID)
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
		cameraActivityService, err := testServiceLayer.CameraActivityServiceFactory.ForTenant(tenantID)
		if err != nil {
			t.Fatalf("tenant 1 service error: %v", err)
		}
		startDate, _ := civil.ParseDate("2025-01-01")
		endDate, _ := civil.ParseDate("2025-02-01")
		for _, crossType := range []models.CrossType{models.CrossTypeIn, models.CrossTypeOut} {
			counts, err := cameraActivityService.GetCameraDailyCrossCountsInRange(ctx, 1, startDate, endDate, crossType, models.DetectionTypePerson)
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
		cameraActivityService, err := testServiceLayer.CameraActivityServiceFactory.ForTenant(tenantID)
		if err != nil {
			t.Fatalf("tenant 2 connection error: %v", err)
		}

		startDate, _ := civil.ParseDate("2025-02-01")
		endDate, _ := civil.ParseDate("2025-03-01")
		for _, crossType := range []models.CrossType{models.CrossTypeIn, models.CrossTypeOut} {
			counts, err := cameraActivityService.GetCameraDailyCrossCountsInRange(ctx, 1, startDate, endDate, crossType, models.DetectionTypePerson)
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

func TestRequestBodyLimit(t *testing.T) {
	ctx := context.Background()
	authService := auth.NewMockAuthService()
	authService.BuildUserAuthInformationFromRequestContextFunc = func(ctx context.Context) (*auth.UserAuthInformation, error) {
		return &auth.UserAuthInformation{IsSystemAdmin: true}, nil
	}

	testStorageLayer, err := storage.BootstrapStorageLayerFromEnv(ctx)
	if err != nil {
		t.Fatalf("Error on bootstrap test storage layer: %v", err)
	}
	defer testStorageLayer.Close()

	testServiceLayer, err := service.BootstrapServiceLayer(ctx, service.ServiceDependencies{
		AuthService:                authService,
		BaseStore:                  testStorageLayer.BaseStore,
		TenantManagementRepository: testStorageLayer.TenantManagementRepository,
		TenantManagementStore:      testStorageLayer.TenantManagementStore,
		SecretsStorage:             testStorageLayer.SecretsStorage,
		SchemaManager:              testStorageLayer.SchemaManager,
		TenantRepository:           testStorageLayer.TenantRepository,
		TenantStore:                testStorageLayer.TenantStore,
		CameraStatusMapProvider:    camerastatus.NewCameraStatusMap,
	})
	if err != nil {
		t.Fatalf("Error on bootstrap test service layer: %v", err)
	}

	tenant, err := testServiceLayer.TenantManagementService.CreateTenant(ctx, "Body limit tenant")
	if err != nil {
		t.Fatalf("Error on create tenant: %v", err)
	}

	server := httptest.NewServer(NewServer(authService, testServiceLayer.TenantManagementService, testServiceLayer.TenantServiceFactory, testServiceLayer.CameraActivityServiceFactory, []string{}))
	defer server.Close()

	// The name column is unbounded text, so an oversized name that got past the limit would be stored.
	oversizedBody := `{"name": "` + strings.Repeat("a", maxRequestBodyBytes) + `"}`
	tests := []struct {
		name       string
		body       string
		chunked    bool
		wantStatus int
	}{
		{name: "oversized", body: oversizedBody, wantStatus: http.StatusRequestEntityTooLarge},
		{name: "oversized chunked", body: oversizedBody, chunked: true, wantStatus: http.StatusRequestEntityTooLarge},
		{name: "oversized after the JSON value", body: `{"name": "Padded"}` + strings.Repeat(" ", maxRequestBodyBytes), wantStatus: http.StatusRequestEntityTooLarge},
		{name: "malformed", body: `{"name": `, wantStatus: http.StatusBadRequest},
		{name: "trailing data", body: `{"name": "Trailing"} junk`, wantStatus: http.StatusBadRequest},
		{name: "valid", body: `{"name": "Building 1"}`, wantStatus: http.StatusCreated},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodPost, server.URL+ROUTE_CAMERA_GROUPINGS, strings.NewReader(tc.body))
			if err != nil {
				t.Fatalf("Failed to build request: %v", err)
			}
			req.Header.Set(constants.TENANT_ID_HEADER, tenant.ID.String())
			if tc.chunked {
				// An unknown length makes the client send the body chunked, with no Content-Length to check.
				req.ContentLength = -1
			}
			resp, err := server.Client().Do(req)
			if err != nil {
				t.Fatalf("Failed to send request: %v", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("Expected status %d, got %d", tc.wantStatus, resp.StatusCode)
			}
		})
	}

	tenantService, err := testServiceLayer.TenantServiceFactory.ForTenant(tenant.ID)
	if err != nil {
		t.Fatalf("Error on get tenant service: %v", err)
	}
	groupings, err := tenantService.GetAllCameraGroups(ctx)
	if err != nil {
		t.Fatalf("Error on get camera groupings: %v", err)
	}
	if len(groupings) != 1 || groupings[0].Name != "Building 1" {
		t.Fatalf("Expected only the valid request to create a grouping, found %d groupings", len(groupings))
	}
}
