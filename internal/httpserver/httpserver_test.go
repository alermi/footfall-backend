package httpserver

import (
	"context"
	"encoding/json"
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
	seeded, err := devutils.SeedTenants(ctx, testServiceLayer.TenantManagementService, testServiceLayer.TenantServiceFactory, seedConfig)
	if err != nil {
		t.Fatalf("Error on seed tenants: %v", err)
	}

	// One mock user sends the requests for both tenants, so it belongs to both organizations.
	authService.BuildUserAuthInformationFromRequestContextFunc = func(ctx context.Context) (*auth.UserAuthInformation, error) {
		return &auth.UserAuthInformation{ClerkUserID: "", IsSystemAdmin: false, ClerkOrganizationIDs: []string{seedConfig.Tenants[0].ClerkOrgID, seedConfig.Tenants[1].ClerkOrgID}}, nil
	}
	server := httptest.NewServer(NewServer(authService, testServiceLayer.TenantManagementService, testServiceLayer.TenantServiceFactory, testServiceLayer.CameraActivityServiceFactory, []string{}))
	defer server.Close()

	det := string(models.DetectionTypePerson)
	requestBody1 := fmt.Sprintf(`{
		"start_date": "2025-01-01",
		"end_date": "2025-02-01",
		"detection_type": "%s"
	}`, det)
	requestBody2 := fmt.Sprintf(`{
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
		resp1, e := testutils.SendRequestToServer(server, http.MethodPost, fmt.Sprintf("/cameras/%d/activity-backfills", seeded[0].Camera.ID), requestBody1, seeded[0].Tenant.ID)
		if e != nil {
			err1 = e
			return
		}
		defer resp1.Body.Close()
	}()

	// Send second request
	go func() {
		defer wg.Done()
		resp2, e := testutils.SendRequestToServer(server, http.MethodPost, fmt.Sprintf("/cameras/%d/activity-backfills", seeded[1].Camera.ID), requestBody2, seeded[1].Tenant.ID)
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
		tenantID := seeded[0].Tenant.ID
		cameraActivityService, err := testServiceLayer.CameraActivityServiceFactory.ForTenant(tenantID)
		if err != nil {
			t.Fatalf("tenant 1 service error: %v", err)
		}
		startDate, _ := civil.ParseDate("2025-01-01")
		endDate, _ := civil.ParseDate("2025-02-01")
		for _, crossType := range []models.CrossType{models.CrossTypeIn, models.CrossTypeOut} {
			counts, err := cameraActivityService.GetCameraDailyCrossCountsInRange(ctx, seeded[0].Camera.ID, startDate, endDate, crossType, models.DetectionTypePerson)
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
		tenantID := seeded[1].Tenant.ID
		cameraActivityService, err := testServiceLayer.CameraActivityServiceFactory.ForTenant(tenantID)
		if err != nil {
			t.Fatalf("tenant 2 connection error: %v", err)
		}

		startDate, _ := civil.ParseDate("2025-02-01")
		endDate, _ := civil.ParseDate("2025-03-01")
		for _, crossType := range []models.CrossType{models.CrossTypeIn, models.CrossTypeOut} {
			counts, err := cameraActivityService.GetCameraDailyCrossCountsInRange(ctx, seeded[1].Camera.ID, startDate, endDate, crossType, models.DetectionTypePerson)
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
	tenantServer := newTenantTestServer(t)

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
			req, err := http.NewRequest(http.MethodPost, tenantServer.server.URL+ROUTE_CAMERA_GROUPINGS, strings.NewReader(tc.body))
			if err != nil {
				t.Fatalf("Failed to build request: %v", err)
			}
			req.Header.Set(constants.TENANT_ID_HEADER, tenantServer.tenantID.String())
			if tc.chunked {
				// An unknown length makes the client send the body chunked, with no Content-Length to check.
				req.ContentLength = -1
			}
			resp, err := tenantServer.server.Client().Do(req)
			if err != nil {
				t.Fatalf("Failed to send request: %v", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("Expected status %d, got %d", tc.wantStatus, resp.StatusCode)
			}
		})
	}

	status, body := sendRequest(t, tenantServer, http.MethodGet, ROUTE_CAMERA_GROUPINGS, "")
	if status != http.StatusOK {
		t.Fatalf("Expected status %d from GET %s, got %d: %s", http.StatusOK, ROUTE_CAMERA_GROUPINGS, status, body)
	}
	var groupings []cameraGroupingJSON
	if err := json.Unmarshal(body, &groupings); err != nil {
		t.Fatalf("Failed to decode the groupings %s: %v", body, err)
	}
	if len(groupings) != 1 || groupings[0].Name != "Building 1" {
		t.Fatalf("Expected only the valid request to create a grouping, found %d groupings", len(groupings))
	}
}

func TestUnmatchedRequestsGetJSONNotFound(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	requests := []struct {
		method string
		path   string
	}{
		{method: http.MethodGet, path: "/no-such-route"},
		// A wrong method on an existing path gets a 404 too: the API sends no 405s.
		{method: http.MethodPut, path: ROUTE_CAMERAS},
	}
	for _, req := range requests {
		t.Run(req.method+" "+req.path, func(t *testing.T) {
			status, body := sendRequest(t, tenantServer, req.method, req.path, "")
			if status != http.StatusNotFound {
				t.Fatalf("Expected status %d, got %d: %s", http.StatusNotFound, status, body)
			}
			if got := codeFromErrorBody(t, body); got != "not_found" {
				t.Errorf("Expected error code %q, got %s", "not_found", body)
			}
		})
	}
}
