package httpserver

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go-listen/internal/auth"
	"go-listen/internal/cameraproxy"
	"go-listen/internal/camerastatus"
	"go-listen/internal/models"
	"go-listen/internal/service"
	"go-listen/internal/storage"
	"go-listen/internal/testutils"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

var _ service.ActivityFetcher = reachableCameraFetcher{}

// reachableCameraFetcher stands in for the camera SDK. POST /cameras checks the camera connection
// before it creates anything, and these tests have no camera.
type reachableCameraFetcher struct{}

func (reachableCameraFetcher) CheckCameraConnection(ctx context.Context, credentials models.CameraCredentials, config models.CameraConnectionConfig) error {
	return nil
}

func (reachableCameraFetcher) FetchActivityData(ctx context.Context, fetchParams cameraproxy.FetchParams) (cameraproxy.FetchOutput, error) {
	return cameraproxy.FetchOutput{}, errors.New("reachableCameraFetcher has no activity to fetch")
}

type tenantTestServer struct {
	server        *httptest.Server
	tenantID      uuid.UUID
	storageLayer  storage.StorageLayer
	tenantService *service.TenantService
}

// newTenantTestServer creates a tenant on every call, so this file has to sort after
// httpserver_test.go: TestHandleFetchMissingDatesConcurrencyDifferentCameras uses the first two
// tenants GetAllTenants returns, and Go runs test files in name order.
func newTenantTestServer(t *testing.T) tenantTestServer {
	t.Helper()
	ctx := t.Context()

	storageLayer, err := storage.BootstrapStorageLayerFromEnv(ctx)
	if err != nil {
		t.Fatalf("Failed to bootstrap the storage layer: %v", err)
	}
	t.Cleanup(func() { _ = storageLayer.Close() })

	authService := auth.NewMockAuthService()
	serviceLayer, err := service.BootstrapServiceLayer(ctx, service.ServiceDependencies{
		AuthService:                authService,
		BaseStore:                  storageLayer.BaseStore,
		TenantManagementRepository: storageLayer.TenantManagementRepository,
		TenantManagementStore:      storageLayer.TenantManagementStore,
		SecretsStorage:             storageLayer.SecretsStorage,
		SchemaManager:              storageLayer.SchemaManager,
		TenantRepository:           storageLayer.TenantRepository,
		TenantStore:                storageLayer.TenantStore,
		ActivityFetcher:            reachableCameraFetcher{},
		CameraStatusMapProvider:    camerastatus.NewCameraStatusMap,
	})
	if err != nil {
		t.Fatalf("Failed to bootstrap the service layer: %v", err)
	}

	tenant, err := serviceLayer.TenantManagementService.CreateTenant(ctx, "Camera routes test tenant")
	if err != nil {
		t.Fatalf("Failed to create the tenant: %v", err)
	}
	// clerk_organization_id is unique, so every tenant needs its own org.
	clerkOrgID := "org_" + uuid.NewString()
	if err := serviceLayer.TenantManagementService.AssociateTenantWithClerkOrg(ctx, tenant.ID, clerkOrgID); err != nil {
		t.Fatalf("Failed to associate the tenant with a Clerk org: %v", err)
	}
	// The caller is a member of the tenant's org rather than a system admin, so WithTenantID checks
	// the membership the way it does for a real user.
	authService.BuildUserAuthInformationFromRequestContextFunc = func(ctx context.Context) (*auth.UserAuthInformation, error) {
		return &auth.UserAuthInformation{ClerkOrganizationIDs: []string{clerkOrgID}}, nil
	}

	tenantService, err := serviceLayer.TenantServiceFactory.ForTenant(tenant.ID)
	if err != nil {
		t.Fatalf("Failed to build the tenant service: %v", err)
	}

	server := httptest.NewServer(NewServer(authService, serviceLayer.TenantManagementService, serviceLayer.TenantServiceFactory, serviceLayer.CameraActivityServiceFactory, []string{}))
	t.Cleanup(server.Close)

	return tenantTestServer{
		server:        server,
		tenantID:      tenant.ID,
		storageLayer:  storageLayer,
		tenantService: tenantService,
	}
}

// insertTestGroupings gives the groupings fixed IDs so a test table can name them. POST
// /camera-groupings doesn't return the ID it assigns.
func insertTestGroupings(t *testing.T, tenantServer tenantTestServer, groupingIDs []uint) {
	t.Helper()
	if err := tenantServer.storageLayer.TenantStore.WithTenantTx(t.Context(), tenantServer.tenantID, func(tx storage.TenantTx) error {
		for _, groupingID := range groupingIDs {
			grouping := models.CameraGrouping{ID: groupingID, Name: fmt.Sprintf("Building %d", groupingID)}
			if err := tenantServer.storageLayer.TenantRepository.InsertCameraGrouping(tx, &grouping); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("Failed to insert the test groupings: %v", err)
	}
}

func softDeleteTestGroupings(t *testing.T, tenantServer tenantTestServer, groupingIDs []uint) {
	t.Helper()
	if err := tenantServer.storageLayer.TenantStore.WithTenantTx(t.Context(), tenantServer.tenantID, func(tx storage.TenantTx) error {
		for _, groupingID := range groupingIDs {
			result := tx.Gorm().Delete(&models.CameraGrouping{ID: groupingID})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return fmt.Errorf("grouping %d was not soft-deleted", groupingID)
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("Failed to soft-delete the test groupings: %v", err)
	}
}

func cameraIDsByP2pID(t *testing.T, tenantServer tenantTestServer) map[string]uint {
	t.Helper()
	cameras, err := tenantServer.tenantService.GetAllCameras(t.Context())
	if err != nil {
		t.Fatalf("Failed to get the cameras: %v", err)
	}
	cameraIDs := make(map[string]uint, len(cameras))
	for _, camera := range cameras {
		cameraIDs[camera.P2pId] = camera.ID
	}
	return cameraIDs
}

func sendCamerasRequest(t *testing.T, tenantServer tenantTestServer, method string, body string) (int, []byte) {
	t.Helper()
	resp, err := testutils.SendRequestToServer(tenantServer.server, method, ROUTE_CAMERAS, body, tenantServer.tenantID)
	if err != nil {
		t.Fatalf("Failed to send %s %s: %v", method, ROUTE_CAMERAS, err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("Failed to read the %s %s response: %v", method, ROUTE_CAMERAS, err)
	}
	return resp.StatusCode, respBody
}

func addCameraRequestBody(t *testing.T, p2pID string, groupingIDs []uint) string {
	t.Helper()
	request := map[string]any{
		"p2p_id":   p2pID,
		"port":     8080,
		"p2p_type": "tutk",
		"oem_type": "default",
		"protocol": "https",
		"username": "test-user",
		"password": "test-password",
	}
	if groupingIDs != nil {
		request["camera_grouping_ids"] = groupingIDs
	}
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("Failed to encode the request body: %v", err)
	}
	return string(body)
}

func TestPostCamerasWithGroupings(t *testing.T) {
	tests := []struct {
		testName        string
		groupingIDs     []uint
		wantStatus      int
		wantError       string
		wantGroupingIDs []uint
	}{
		{testName: "without camera_grouping_ids", wantStatus: http.StatusCreated},
		{testName: "two groupings", groupingIDs: []uint{1, 2}, wantStatus: http.StatusCreated, wantGroupingIDs: []uint{1, 2}},
		{testName: "unknown grouping", groupingIDs: []uint{99}, wantStatus: http.StatusBadRequest, wantError: "camera grouping not found"},
		{testName: "soft-deleted grouping", groupingIDs: []uint{3}, wantStatus: http.StatusBadRequest, wantError: "camera grouping not found"},
		{testName: "soft-deleted grouping after a valid one", groupingIDs: []uint{1, 3}, wantStatus: http.StatusBadRequest, wantError: "camera grouping not found"},
	}

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			tenantServer := newTenantTestServer(t)
			insertTestGroupings(t, tenantServer, []uint{1, 2, 3})
			softDeleteTestGroupings(t, tenantServer, []uint{3})

			status, body := sendCamerasRequest(t, tenantServer, http.MethodPost, addCameraRequestBody(t, "test-p2p", tc.groupingIDs))
			if status != tc.wantStatus {
				t.Fatalf("Expected status %d, got %d: %s", tc.wantStatus, status, body)
			}
			if tc.wantError != "" && strings.TrimSpace(string(body)) != tc.wantError {
				t.Errorf("Expected error %q, got %q", tc.wantError, body)
			}

			cameras, err := tenantServer.tenantService.GetAllCamerasIncludingGroupings(t.Context())
			if err != nil {
				t.Fatalf("Failed to get the cameras: %v", err)
			}
			if tc.wantStatus != http.StatusCreated {
				if len(cameras) != 0 {
					t.Errorf("Expected no camera after a rejected request, found %d", len(cameras))
				}
				return
			}
			if len(cameras) != 1 {
				t.Fatalf("Expected one camera, found %d", len(cameras))
			}
			gotGroupingIDs := []uint{}
			for _, grouping := range cameras[0].CameraGroupings {
				gotGroupingIDs = append(gotGroupingIDs, grouping.ID)
			}
			slices.Sort(gotGroupingIDs)
			if !slices.Equal(gotGroupingIDs, tc.wantGroupingIDs) {
				t.Errorf("Expected groupings %v, got %v", tc.wantGroupingIDs, gotGroupingIDs)
			}
		})
	}
}

// cameraJSON and groupingJSON hold the GET /cameras fields the test checks. They don't reuse
// models.Camera, so renaming one of the model's JSON tags breaks the test instead of the clients.
type cameraJSON struct {
	ID              uint           `json:"id"`
	P2pID           string         `json:"p2p_id"`
	CameraGroupings []groupingJSON `json:"camera_groupings"`
}

type groupingJSON struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

// sortedByID orders the cameras and their groupings by ID, because the response's order isn't part
// of the contract. It sorts clones, so the test table isn't modified and an empty slice stays
// distinct from nil for the [] checks.
func sortedByID(cameras []cameraJSON) []cameraJSON {
	sorted := slices.Clone(cameras)
	for i := range sorted {
		sorted[i].CameraGroupings = slices.Clone(sorted[i].CameraGroupings)
		slices.SortFunc(sorted[i].CameraGroupings, func(a, b groupingJSON) int { return cmp.Compare(a.ID, b.ID) })
	}
	slices.SortFunc(sorted, func(a, b cameraJSON) int { return cmp.Compare(a.ID, b.ID) })
	return sorted
}

func TestGetCameras(t *testing.T) {
	type cameraSetup struct {
		p2pID       string
		groupingIDs []uint
	}
	tests := []struct {
		testName      string
		cameras       []cameraSetup
		deletedP2pIDs []string
		want          []cameraJSON
	}{
		{
			testName: "no cameras",
			want:     []cameraJSON{},
		},
		{
			testName: "cameras without groupings",
			cameras:  []cameraSetup{{p2pID: "camera-1"}, {p2pID: "camera-2"}},
			want: []cameraJSON{
				{P2pID: "camera-1", CameraGroupings: []groupingJSON{}},
				{P2pID: "camera-2", CameraGroupings: []groupingJSON{}},
			},
		},
		{
			testName: "cameras with and without groupings",
			cameras: []cameraSetup{
				{p2pID: "camera-1", groupingIDs: []uint{1, 2}},
				{p2pID: "camera-2"},
				{p2pID: "camera-3", groupingIDs: []uint{2}},
			},
			want: []cameraJSON{
				{P2pID: "camera-1", CameraGroupings: []groupingJSON{{ID: 1, Name: "Building 1"}, {ID: 2, Name: "Building 2"}}},
				{P2pID: "camera-2", CameraGroupings: []groupingJSON{}},
				{P2pID: "camera-3", CameraGroupings: []groupingJSON{{ID: 2, Name: "Building 2"}}},
			},
		},
		{
			testName: "deleted camera",
			cameras: []cameraSetup{
				{p2pID: "camera-1", groupingIDs: []uint{1}},
				{p2pID: "camera-2", groupingIDs: []uint{2}},
			},
			deletedP2pIDs: []string{"camera-1"},
			want: []cameraJSON{
				{P2pID: "camera-2", CameraGroupings: []groupingJSON{{ID: 2, Name: "Building 2"}}},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			tenantServer := newTenantTestServer(t)
			insertTestGroupings(t, tenantServer, []uint{1, 2})
			for _, camera := range tc.cameras {
				if status, body := sendCamerasRequest(t, tenantServer, http.MethodPost, addCameraRequestBody(t, camera.p2pID, camera.groupingIDs)); status != http.StatusCreated {
					t.Fatalf("Failed to create camera %s: status %d: %s", camera.p2pID, status, body)
				}
			}
			cameraIDs := cameraIDsByP2pID(t, tenantServer)
			for _, p2pID := range tc.deletedP2pIDs {
				if status, body := sendCamerasRequest(t, tenantServer, http.MethodDelete, fmt.Sprintf(`{"camera_id": %d}`, cameraIDs[p2pID])); status != http.StatusOK {
					t.Fatalf("Failed to delete camera %s: status %d: %s", p2pID, status, body)
				}
			}

			status, body := sendCamerasRequest(t, tenantServer, http.MethodGet, "")
			if status != http.StatusOK {
				t.Fatalf("Expected status %d, got %d: %s", http.StatusOK, status, body)
			}
			var got []cameraJSON
			if err := json.Unmarshal(body, &got); err != nil {
				t.Fatalf("Failed to decode the response %s: %v", body, err)
			}

			want := make([]cameraJSON, 0, len(tc.want))
			for _, camera := range tc.want {
				camera.ID = cameraIDs[camera.P2pID]
				want = append(want, camera)
			}
			// DeepEqual tells an empty slice from nil, so this also checks that empty lists are [] and
			// not null.
			if !reflect.DeepEqual(sortedByID(got), sortedByID(want)) {
				t.Errorf("Expected cameras %+v, got response %s", want, body)
			}
		})
	}
}
