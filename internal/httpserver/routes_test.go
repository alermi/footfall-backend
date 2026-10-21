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
	"maps"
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
	server       *httptest.Server
	tenantID     uuid.UUID
	storageLayer storage.StorageLayer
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

	server := httptest.NewServer(NewServer(authService, serviceLayer.TenantManagementService, serviceLayer.TenantServiceFactory, serviceLayer.CameraActivityServiceFactory, []string{}))
	t.Cleanup(server.Close)

	return tenantTestServer{
		server:       server,
		tenantID:     tenant.ID,
		storageLayer: storageLayer,
	}
}

func sendRequest(t *testing.T, tenantServer tenantTestServer, method string, route string, body string) (int, []byte) {
	t.Helper()
	resp, err := testutils.SendRequestToServer(tenantServer.server, method, route, body, tenantServer.tenantID)
	if err != nil {
		t.Fatalf("Failed to send %s %s: %v", method, route, err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("Failed to read the %s %s response: %v", method, route, err)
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

// cameraJSON and groupingJSON hold the /cameras fields the tests check. They don't reuse
// models.Camera, so renaming one of the model's JSON tags breaks the tests instead of the clients.
type cameraJSON struct {
	ID              uint           `json:"id"`
	P2pID           string         `json:"p2p_id"`
	CameraGroupings []groupingJSON `json:"camera_groupings"`
}

type groupingJSON struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

type cameraGroupingJSON struct {
	ID      uint              `json:"id"`
	Name    string            `json:"name"`
	Cameras []json.RawMessage `json:"cameras"`
}

func createTestGrouping(t *testing.T, tenantServer tenantTestServer, name string) uint {
	t.Helper()
	status, body := sendRequest(t, tenantServer, http.MethodPost, ROUTE_CAMERA_GROUPINGS, fmt.Sprintf(`{"name": %q}`, name))
	if status != http.StatusCreated {
		t.Fatalf("Failed to create grouping %q: status %d: %s", name, status, body)
	}
	var grouping cameraGroupingJSON
	if err := json.Unmarshal(body, &grouping); err != nil {
		t.Fatalf("Failed to decode the created grouping %s: %v", body, err)
	}
	return grouping.ID
}

func createTestCamera(t *testing.T, tenantServer tenantTestServer, p2pID string, groupingIDs []uint) uint {
	t.Helper()
	status, body := sendRequest(t, tenantServer, http.MethodPost, ROUTE_CAMERAS, addCameraRequestBody(t, p2pID, groupingIDs))
	if status != http.StatusCreated {
		t.Fatalf("Failed to create camera %s: status %d: %s", p2pID, status, body)
	}
	var camera cameraJSON
	if err := json.Unmarshal(body, &camera); err != nil {
		t.Fatalf("Failed to decode the created camera %s: %v", body, err)
	}
	return camera.ID
}

func listTestCameras(t *testing.T, tenantServer tenantTestServer) ([]cameraJSON, []byte) {
	t.Helper()
	status, body := sendRequest(t, tenantServer, http.MethodGet, ROUTE_CAMERAS, "")
	if status != http.StatusOK {
		t.Fatalf("Expected status %d from GET %s, got %d: %s", http.StatusOK, ROUTE_CAMERAS, status, body)
	}
	var cameras []cameraJSON
	if err := json.Unmarshal(body, &cameras); err != nil {
		t.Fatalf("Failed to decode the cameras %s: %v", body, err)
	}
	return cameras, body
}

// groupingIDsFor returns nil for no names, so the request leaves camera_grouping_ids out.
func groupingIDsFor(idsByName map[string]uint, names []string) []uint {
	var groupingIDs []uint
	for _, name := range names {
		groupingIDs = append(groupingIDs, idsByName[name])
	}
	return groupingIDs
}

// groupingsJSON returns an empty slice rather than nil for no names, so comparisons check for []
// and not null.
func groupingsJSON(idsByName map[string]uint, names []string) []groupingJSON {
	groupings := make([]groupingJSON, 0, len(names))
	for _, name := range names {
		groupings = append(groupings, groupingJSON{ID: idsByName[name], Name: name})
	}
	return groupings
}

// sortedByID orders the cameras and their groupings by ID, because the response's order isn't part
// of the contract. It sorts clones, so the caller's slices aren't modified and an empty slice stays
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

func TestPostCameraGroupings(t *testing.T) {
	tenantServer := newTenantTestServer(t)

	var created []cameraGroupingJSON
	for _, name := range []string{"Building 1", "Building 2"} {
		status, body := sendRequest(t, tenantServer, http.MethodPost, ROUTE_CAMERA_GROUPINGS, fmt.Sprintf(`{"name": %q}`, name))
		if status != http.StatusCreated {
			t.Fatalf("Expected status %d, got %d: %s", http.StatusCreated, status, body)
		}
		var grouping cameraGroupingJSON
		if err := json.Unmarshal(body, &grouping); err != nil {
			t.Fatalf("Failed to decode the created grouping %s: %v", body, err)
		}
		// A new grouping has no cameras, which GET lists as [] rather than null.
		if grouping.ID == 0 || grouping.Name != name || grouping.Cameras == nil || len(grouping.Cameras) != 0 {
			t.Errorf("Expected grouping %q with an id and no cameras, got %s", name, body)
		}
		created = append(created, grouping)
	}

	status, body := sendRequest(t, tenantServer, http.MethodGet, ROUTE_CAMERA_GROUPINGS, "")
	if status != http.StatusOK {
		t.Fatalf("Expected status %d, got %d: %s", http.StatusOK, status, body)
	}
	var listed []cameraGroupingJSON
	if err := json.Unmarshal(body, &listed); err != nil {
		t.Fatalf("Failed to decode the groupings %s: %v", body, err)
	}
	// The list's order isn't part of the contract.
	byID := func(a, b cameraGroupingJSON) int { return cmp.Compare(a.ID, b.ID) }
	slices.SortFunc(created, byID)
	slices.SortFunc(listed, byID)
	if !reflect.DeepEqual(listed, created) {
		t.Errorf("Expected GET %s to list the groupings as POST returned them, got %s", ROUTE_CAMERA_GROUPINGS, body)
	}
}

func TestPostCamerasWithGroupings(t *testing.T) {
	tests := []struct {
		testName      string
		groupings     []string
		wantStatus    int
		wantError     string
		wantGroupings []string
	}{
		{testName: "without camera_grouping_ids", wantStatus: http.StatusCreated},
		{testName: "two groupings", groupings: []string{"Building 1", "Building 2"}, wantStatus: http.StatusCreated, wantGroupings: []string{"Building 1", "Building 2"}},
		{testName: "unknown grouping", groupings: []string{"Unknown"}, wantStatus: http.StatusBadRequest, wantError: "camera grouping not found"},
		{testName: "soft-deleted grouping", groupings: []string{"Demolished"}, wantStatus: http.StatusBadRequest, wantError: "camera grouping not found"},
		{testName: "soft-deleted grouping with a valid one", groupings: []string{"Building 1", "Demolished"}, wantStatus: http.StatusBadRequest, wantError: "camera grouping not found"},
	}

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			tenantServer := newTenantTestServer(t)
			idsByName := map[string]uint{}
			for _, name := range []string{"Building 1", "Building 2", "Demolished"} {
				idsByName[name] = createTestGrouping(t, tenantServer, name)
			}
			// There's no endpoint for deleting a grouping yet.
			testutils.SoftDeleteGroupings(t, tenantServer.storageLayer.TenantStore, tenantServer.tenantID, []uint{idsByName["Demolished"]})
			// No grouping has an ID above the highest one created, so this one is unknown.
			idsByName["Unknown"] = slices.Max(slices.Collect(maps.Values(idsByName))) + 1

			status, body := sendRequest(t, tenantServer, http.MethodPost, ROUTE_CAMERAS, addCameraRequestBody(t, "test-p2p", groupingIDsFor(idsByName, tc.groupings)))
			if status != tc.wantStatus {
				t.Fatalf("Expected status %d, got %d: %s", tc.wantStatus, status, body)
			}
			listed, listBody := listTestCameras(t, tenantServer)
			if tc.wantStatus != http.StatusCreated {
				if got := strings.TrimSpace(string(body)); got != tc.wantError {
					t.Errorf("Expected error %q, got %q", tc.wantError, got)
				}
				if len(listed) != 0 {
					t.Errorf("Expected no camera after a rejected request, got %s", listBody)
				}
				return
			}

			var created cameraJSON
			if err := json.Unmarshal(body, &created); err != nil {
				t.Fatalf("Failed to decode the created camera %s: %v", body, err)
			}
			if created.ID == 0 {
				t.Errorf("Expected the created camera to have an id, got %s", body)
			}
			want := []cameraJSON{{ID: created.ID, P2pID: "test-p2p", CameraGroupings: groupingsJSON(idsByName, tc.wantGroupings)}}
			if !reflect.DeepEqual(sortedByID([]cameraJSON{created}), sortedByID(want)) {
				t.Errorf("Expected the created camera %+v, got %s", want, body)
			}
			// POST returns the camera in the shape GET lists it, so the two have to match.
			if !reflect.DeepEqual(sortedByID(listed), sortedByID([]cameraJSON{created})) {
				t.Errorf("Expected GET %s to list the camera POST returned, %s, got %s", ROUTE_CAMERAS, body, listBody)
			}
		})
	}
}

func TestGetCameras(t *testing.T) {
	type cameraSetup struct {
		p2pID     string
		groupings []string
	}
	tests := []struct {
		testName      string
		cameras       []cameraSetup
		deletedP2pIDs []string
		want          map[string][]string
	}{
		{
			testName: "no cameras",
			want:     map[string][]string{},
		},
		{
			testName: "cameras without groupings",
			cameras:  []cameraSetup{{p2pID: "camera-1"}, {p2pID: "camera-2"}},
			want:     map[string][]string{"camera-1": {}, "camera-2": {}},
		},
		{
			testName: "cameras with and without groupings",
			cameras: []cameraSetup{
				{p2pID: "camera-1", groupings: []string{"Building 1", "Building 2"}},
				{p2pID: "camera-2"},
				{p2pID: "camera-3", groupings: []string{"Building 2"}},
			},
			want: map[string][]string{"camera-1": {"Building 1", "Building 2"}, "camera-2": {}, "camera-3": {"Building 2"}},
		},
		{
			testName: "deleted camera",
			cameras: []cameraSetup{
				{p2pID: "camera-1", groupings: []string{"Building 1"}},
				{p2pID: "camera-2", groupings: []string{"Building 2"}},
			},
			deletedP2pIDs: []string{"camera-1"},
			want:          map[string][]string{"camera-2": {"Building 2"}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			tenantServer := newTenantTestServer(t)
			idsByName := map[string]uint{}
			for _, name := range []string{"Building 1", "Building 2"} {
				idsByName[name] = createTestGrouping(t, tenantServer, name)
			}
			cameraIDs := map[string]uint{}
			for _, camera := range tc.cameras {
				cameraIDs[camera.p2pID] = createTestCamera(t, tenantServer, camera.p2pID, groupingIDsFor(idsByName, camera.groupings))
			}
			for _, p2pID := range tc.deletedP2pIDs {
				if status, body := sendRequest(t, tenantServer, http.MethodDelete, ROUTE_CAMERAS, fmt.Sprintf(`{"camera_id": %d}`, cameraIDs[p2pID])); status != http.StatusOK {
					t.Fatalf("Failed to delete camera %s: status %d: %s", p2pID, status, body)
				}
			}

			got, body := listTestCameras(t, tenantServer)
			want := make([]cameraJSON, 0, len(tc.want))
			for p2pID, groupings := range tc.want {
				want = append(want, cameraJSON{ID: cameraIDs[p2pID], P2pID: p2pID, CameraGroupings: groupingsJSON(idsByName, groupings)})
			}
			// DeepEqual tells an empty slice from nil, so this also checks that empty lists are [] and
			// not null.
			if !reflect.DeepEqual(sortedByID(got), sortedByID(want)) {
				t.Errorf("Expected cameras %+v, got response %s", sortedByID(want), body)
			}
		})
	}
}
