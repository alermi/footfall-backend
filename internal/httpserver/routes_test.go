package httpserver

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"testing"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"

	"github.com/alermi/footfall-backend/internal/auth"
	"github.com/alermi/footfall-backend/internal/cameraproxy"
	"github.com/alermi/footfall-backend/internal/camerastatus"
	"github.com/alermi/footfall-backend/internal/models"
	"github.com/alermi/footfall-backend/internal/service"
	"github.com/alermi/footfall-backend/internal/storage"
	"github.com/alermi/footfall-backend/internal/testutils"
)

var _ service.ActivityFetcher = fakeCameraFetcher{}

// fakeCameraFetcher stands in for the camera SDK in the tests that never fetch activity.
type fakeCameraFetcher struct{}

func (fakeCameraFetcher) FetchActivityData(ctx context.Context, fetchParams cameraproxy.FetchParams) (cameraproxy.FetchOutput, error) {
	return cameraproxy.FetchOutput{}, errors.New("fakeCameraFetcher has no activity to fetch")
}

// cameraOutcomeFetcher stands in for the camera SDK in the backfill tests. Every camera it's asked
// about ends with outcome, or goes unreported when outcome is nil, and it fetches no counts.
type cameraOutcomeFetcher struct {
	outcome *cameraproxy.CameraSummary
}

func (f cameraOutcomeFetcher) FetchActivityData(ctx context.Context, fetchParams cameraproxy.FetchParams) (cameraproxy.FetchOutput, error) {
	var output cameraproxy.FetchOutput
	if f.outcome == nil {
		return output, nil
	}
	for _, cameraFetchGroup := range fetchParams.CameraFetchGroups {
		summary := *f.outcome
		summary.CameraID = cameraFetchGroup.CameraID
		output.CameraSummaries = append(output.CameraSummaries, summary)
	}
	return output, nil
}

type tenantTestServer struct {
	server                  *httptest.Server
	tenantID                uuid.UUID
	clerkOrgID              string
	storageLayer            storage.Layer
	authService             *auth.MockService
	tenantManagementService *service.TenantManagementService
}

func createTenantWithOrg(t *testing.T, tenantManagementService *service.TenantManagementService, name string) (uuid.UUID, string) {
	t.Helper()
	ctx := t.Context()
	tenant, err := tenantManagementService.CreateTenant(ctx, name)
	if err != nil {
		t.Fatalf("Failed to create tenant %q: %v", name, err)
	}
	// clerk_organization_id is unique, so every tenant needs its own org.
	clerkOrgID := "org_" + uuid.NewString()
	if err := tenantManagementService.AssociateTenantWithClerkOrg(ctx, tenant.ID, clerkOrgID); err != nil {
		t.Fatalf("Failed to associate tenant %q with a Clerk org: %v", name, err)
	}
	return tenant.ID, clerkOrgID
}

func newTenantTestServer(t *testing.T) tenantTestServer {
	t.Helper()
	return newTenantTestServerWithFetcher(t, fakeCameraFetcher{})
}

func newTenantTestServerWithFetcher(t *testing.T, activityFetcher service.ActivityFetcher) tenantTestServer {
	t.Helper()
	ctx := t.Context()

	storageLayer, err := storage.BootstrapFromEnv(ctx)
	if err != nil {
		t.Fatalf("Failed to bootstrap the storage layer: %v", err)
	}
	t.Cleanup(func() { _ = storageLayer.Close() })

	authService := auth.NewMockService()
	serviceLayer, err := service.Bootstrap(ctx, service.Dependencies{
		AuthService:                authService,
		BaseStore:                  storageLayer.BaseStore,
		TenantManagementRepository: storageLayer.TenantManagementRepository,
		TenantManagementStore:      storageLayer.TenantManagementStore,
		SecretsStorage:             storageLayer.SecretsStorage,
		SchemaManager:              storageLayer.SchemaManager,
		TenantRepository:           storageLayer.TenantRepository,
		TenantStore:                storageLayer.TenantStore,
		ActivityFetcher:            activityFetcher,
		CameraStatusMapProvider:    camerastatus.NewMap,
	})
	if err != nil {
		t.Fatalf("Failed to bootstrap the service layer: %v", err)
	}

	tenantID, clerkOrgID := createTenantWithOrg(t, serviceLayer.TenantManagementService, "Camera routes test tenant")
	// The caller is a member of the tenant's org rather than a system admin, so WithTenantID checks
	// the membership the way it does for a real user.
	authService.BuildUserAuthInformationFromRequestContextFunc = func(ctx context.Context) (*auth.UserAuthInformation, error) {
		return &auth.UserAuthInformation{ClerkOrganizationIDs: []string{clerkOrgID}}, nil
	}
	// The mock's default returns the same org ID every time, and clerk_organization_id is unique.
	authService.CreateClerkOrganizationFunc = func(ctx context.Context, creatorID string, tenantID uuid.UUID, orgName string) (string, error) {
		return "org_" + uuid.NewString(), nil
	}

	server := httptest.NewServer(NewServer(authService, serviceLayer.TenantManagementService, serviceLayer.TenantServiceFactory, serviceLayer.CameraActivityServiceFactory))
	t.Cleanup(server.Close)

	return tenantTestServer{
		server:                  server,
		tenantID:                tenantID,
		clerkOrgID:              clerkOrgID,
		storageLayer:            storageLayer,
		authService:             authService,
		tenantManagementService: serviceLayer.TenantManagementService,
	}
}

func (s tenantTestServer) setCaller(caller *auth.UserAuthInformation) {
	s.authService.BuildUserAuthInformationFromRequestContextFunc = func(ctx context.Context) (*auth.UserAuthInformation, error) {
		return caller, nil
	}
}

func sendRequest(t *testing.T, tenantServer tenantTestServer, method string, route string, body string) (int, []byte) {
	t.Helper()
	return sendRequestWithTenantHeader(t, tenantServer, method, route, body, tenantServer.tenantID)
}

func sendRequestWithTenantHeader(t *testing.T, tenantServer tenantTestServer, method string, route string, body string, headerTenantID uuid.UUID) (int, []byte) {
	t.Helper()
	resp, err := testutils.SendRequestToServer(tenantServer.server, method, route, body, headerTenantID)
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

func addRaySharpCameraRequestBody(t *testing.T, p2pID string, groupingIDs []uint) string {
	t.Helper()
	request := map[string]any{
		"type":     "raysharp",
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

func addDahuaCameraRequestBody(t *testing.T, serialNumber string, groupingIDs []uint) string {
	t.Helper()
	request := map[string]any{"type": "dahua", "serial_number": serialNumber}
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
	P2PID           string         `json:"p2p_id"`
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
	status, body := sendRequest(t, tenantServer, http.MethodPost, RouteCameraGroupings, fmt.Sprintf(`{"name": %q}`, name))
	if status != http.StatusCreated {
		t.Fatalf("Failed to create grouping %q: status %d: %s", name, status, body)
	}
	var grouping cameraGroupingJSON
	if err := json.Unmarshal(body, &grouping); err != nil {
		t.Fatalf("Failed to decode the created grouping %s: %v", body, err)
	}
	return grouping.ID
}

func deleteTestGrouping(t *testing.T, tenantServer tenantTestServer, groupingID uint) {
	t.Helper()
	status, body := sendRequest(t, tenantServer, http.MethodDelete, fmt.Sprintf("/camera-groupings/%d", groupingID), "")
	if status != http.StatusOK {
		t.Fatalf("Failed to delete grouping %d: status %d: %s", groupingID, status, body)
	}
}

func createTestRaySharpCamera(t *testing.T, tenantServer tenantTestServer, p2pID string, groupingIDs []uint) uint {
	t.Helper()
	return postTestCamera(t, tenantServer, addRaySharpCameraRequestBody(t, p2pID, groupingIDs))
}

func createTestDahuaCamera(t *testing.T, tenantServer tenantTestServer, serialNumber string, groupingIDs []uint) uint {
	t.Helper()
	return postTestCamera(t, tenantServer, addDahuaCameraRequestBody(t, serialNumber, groupingIDs))
}

func postTestCamera(t *testing.T, tenantServer tenantTestServer, requestBody string) uint {
	t.Helper()
	status, body := sendRequest(t, tenantServer, http.MethodPost, RouteCameras, requestBody)
	if status != http.StatusCreated {
		t.Fatalf("Failed to create camera %s: status %d: %s", requestBody, status, body)
	}
	var camera cameraJSON
	if err := json.Unmarshal(body, &camera); err != nil {
		t.Fatalf("Failed to decode the created camera %s: %v", body, err)
	}
	return camera.ID
}

func listTestCameras(t *testing.T, tenantServer tenantTestServer) ([]cameraJSON, []byte) {
	t.Helper()
	status, body := sendRequest(t, tenantServer, http.MethodGet, RouteCameras, "")
	if status != http.StatusOK {
		t.Fatalf("Expected status %d from GET %s, got %d: %s", http.StatusOK, RouteCameras, status, body)
	}
	var cameras []cameraJSON
	if err := json.Unmarshal(body, &cameras); err != nil {
		t.Fatalf("Failed to decode the cameras %s: %v", body, err)
	}
	return cameras, body
}

func listTestCameraPorts(t *testing.T, tenantServer tenantTestServer) map[uint]int {
	t.Helper()
	_, body := listTestCameras(t, tenantServer)
	var cameras []struct {
		ID   uint `json:"id"`
		Port int  `json:"port"`
	}
	if err := json.Unmarshal(body, &cameras); err != nil {
		t.Fatalf("Failed to decode the cameras %s: %v", body, err)
	}
	ports := make(map[uint]int, len(cameras))
	for _, camera := range cameras {
		ports[camera.ID] = camera.Port
	}
	return ports
}

func listTestCameraGroupingIDs(t *testing.T, tenantServer tenantTestServer) map[uint][]uint {
	t.Helper()
	cameras, _ := listTestCameras(t, tenantServer)
	groupingIDs := make(map[uint][]uint, len(cameras))
	for _, camera := range sortedByID(cameras) {
		groupingIDs[camera.ID] = make([]uint, 0, len(camera.CameraGroupings))
		for _, grouping := range camera.CameraGroupings {
			groupingIDs[camera.ID] = append(groupingIDs[camera.ID], grouping.ID)
		}
	}
	return groupingIDs
}

func listTestGroupingNames(t *testing.T, tenantServer tenantTestServer) map[uint]string {
	t.Helper()
	status, body := sendRequest(t, tenantServer, http.MethodGet, RouteCameraGroupings, "")
	if status != http.StatusOK {
		t.Fatalf("Expected status %d from GET %s, got %d: %s", http.StatusOK, RouteCameraGroupings, status, body)
	}
	var groupings []cameraGroupingJSON
	if err := json.Unmarshal(body, &groupings); err != nil {
		t.Fatalf("Failed to decode the groupings %s: %v", body, err)
	}
	names := make(map[uint]string, len(groupings))
	for _, grouping := range groupings {
		names[grouping.ID] = grouping.Name
	}
	return names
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

// sameJSON compares every field, so a field that shouldn't be there makes a difference too.
func sameJSON(t *testing.T, got []byte, want string) bool {
	t.Helper()
	var gotValue, wantValue any
	if err := json.Unmarshal(got, &gotValue); err != nil {
		t.Fatalf("Failed to decode %s: %v", got, err)
	}
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatalf("Failed to decode %s: %v", want, err)
	}
	return reflect.DeepEqual(gotValue, wantValue)
}

// Tests check an error's code rather than its message, because clients switch on the code and the
// message can be reworded.
func codeFromErrorBody(t *testing.T, body []byte) string {
	t.Helper()
	var errorBody struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(body, &errorBody); err != nil {
		t.Fatalf("Failed to decode the error body %s: %v", body, err)
	}
	return errorBody.Code
}

func TestPostCameraGroupings(t *testing.T) {
	tenantServer := newTenantTestServer(t)

	var created []cameraGroupingJSON
	for _, name := range []string{"Building 1", "Building 2"} {
		status, body := sendRequest(t, tenantServer, http.MethodPost, RouteCameraGroupings, fmt.Sprintf(`{"name": %q}`, name))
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

	status, body := sendRequest(t, tenantServer, http.MethodGet, RouteCameraGroupings, "")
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
		t.Errorf("Expected GET %s to list the groupings as POST returned them, got %s", RouteCameraGroupings, body)
	}
}

func TestPatchCameraGrouping(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	groupingID := createTestGrouping(t, tenantServer, "Biulding 1")
	otherGroupingID := createTestGrouping(t, tenantServer, "Building 2")
	cameraID := createTestRaySharpCamera(t, tenantServer, "camera-1", []uint{groupingID, otherGroupingID})

	path := fmt.Sprintf("/camera-groupings/%d", groupingID)
	if status, body := sendRequest(t, tenantServer, http.MethodPatch, path, `{"name": "Building 1"}`); status != http.StatusOK {
		t.Fatalf("Expected status %d from PATCH %s, got %d: %s", http.StatusOK, path, status, body)
	}

	wantNames := map[uint]string{groupingID: "Building 1", otherGroupingID: "Building 2"}
	if gotNames := listTestGroupingNames(t, tenantServer); !maps.Equal(gotNames, wantNames) {
		t.Errorf("Expected names by grouping ID %v, got %v", wantNames, gotNames)
	}
	// The camera is still in both groupings, and lists them by their current names.
	wantCameras := []cameraJSON{{ID: cameraID, P2PID: "camera-1", CameraGroupings: []groupingJSON{
		{ID: groupingID, Name: "Building 1"},
		{ID: otherGroupingID, Name: "Building 2"},
	}}}
	if gotCameras, body := listTestCameras(t, tenantServer); !reflect.DeepEqual(sortedByID(gotCameras), sortedByID(wantCameras)) {
		t.Errorf("Expected cameras %+v, got %s", wantCameras, body)
	}
}

func TestPatchCameraGroupingWithoutName(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	groupingID := createTestGrouping(t, tenantServer, "Building 1")
	path := fmt.Sprintf("/camera-groupings/%d", groupingID)

	for _, requestBody := range []string{`{}`, `{"name": null}`, `{"name": ""}`} {
		t.Run(requestBody, func(t *testing.T) {
			status, body := sendRequest(t, tenantServer, http.MethodPatch, path, requestBody)
			if status != http.StatusBadRequest {
				t.Fatalf("Expected status %d from PATCH %s, got %d: %s", http.StatusBadRequest, path, status, body)
			}
			if got := codeFromErrorBody(t, body); got != "bad_request" {
				t.Errorf("Expected error code %q, got %s", "bad_request", body)
			}
		})
	}

	wantNames := map[uint]string{groupingID: "Building 1"}
	if gotNames := listTestGroupingNames(t, tenantServer); !maps.Equal(gotNames, wantNames) {
		t.Errorf("Expected names by grouping ID %v, got %v", wantNames, gotNames)
	}
}

func TestPatchMissingCameraGrouping(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	groupingID := createTestGrouping(t, tenantServer, "Building 1")

	// A route that doesn't exist gets the same 404 as a missing grouping, so this shows that the 404s
	// below are about the grouping.
	path := fmt.Sprintf("/camera-groupings/%d", groupingID)
	if status, body := sendRequest(t, tenantServer, http.MethodPatch, path, `{"name": "Demolished"}`); status != http.StatusOK {
		t.Fatalf("Expected status %d from PATCH %s, got %d: %s", http.StatusOK, path, status, body)
	}
	deleteTestGrouping(t, tenantServer, groupingID)

	tests := []struct {
		testName   string
		groupingID uint
	}{
		// No grouping has an ID above the only one created, so this one is unknown.
		{testName: "unknown grouping", groupingID: groupingID + 1},
		{testName: "deleted grouping", groupingID: groupingID},
	}
	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			path := fmt.Sprintf("/camera-groupings/%d", tc.groupingID)
			status, body := sendRequest(t, tenantServer, http.MethodPatch, path, `{"name": "Building 2"}`)
			if status != http.StatusNotFound {
				t.Fatalf("Expected status %d from PATCH %s, got %d: %s", http.StatusNotFound, path, status, body)
			}
			if got := codeFromErrorBody(t, body); got != "not_found" {
				t.Errorf("Expected error code %q, got %s", "not_found", body)
			}
		})
	}
}

func TestPostCamerasWithGroupings(t *testing.T) {
	tests := []struct {
		testName      string
		groupings     []string
		wantStatus    int
		wantCode      string
		wantGroupings []string
	}{
		{testName: "without camera_grouping_ids", wantStatus: http.StatusCreated},
		{testName: "two groupings", groupings: []string{"Building 1", "Building 2"}, wantStatus: http.StatusCreated, wantGroupings: []string{"Building 1", "Building 2"}},
		{testName: "unknown grouping", groupings: []string{"Unknown"}, wantStatus: http.StatusBadRequest, wantCode: "camera_grouping_not_found"},
		{testName: "deleted grouping", groupings: []string{"Demolished"}, wantStatus: http.StatusBadRequest, wantCode: "camera_grouping_not_found"},
		{testName: "deleted grouping with a valid one", groupings: []string{"Building 1", "Demolished"}, wantStatus: http.StatusBadRequest, wantCode: "camera_grouping_not_found"},
	}

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			tenantServer := newTenantTestServer(t)
			idsByName := map[string]uint{}
			for _, name := range []string{"Building 1", "Building 2", "Demolished"} {
				idsByName[name] = createTestGrouping(t, tenantServer, name)
			}
			deleteTestGrouping(t, tenantServer, idsByName["Demolished"])
			// No grouping has an ID above the highest one created, so this one is unknown.
			idsByName["Unknown"] = slices.Max(slices.Collect(maps.Values(idsByName))) + 1

			status, body := sendRequest(t, tenantServer, http.MethodPost, RouteCameras, addRaySharpCameraRequestBody(t, "test-p2p", groupingIDsFor(idsByName, tc.groupings)))
			if status != tc.wantStatus {
				t.Fatalf("Expected status %d, got %d: %s", tc.wantStatus, status, body)
			}
			listed, listBody := listTestCameras(t, tenantServer)
			if tc.wantStatus != http.StatusCreated {
				if got := codeFromErrorBody(t, body); got != tc.wantCode {
					t.Errorf("Expected error code %q, got %s", tc.wantCode, body)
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
			want := []cameraJSON{{ID: created.ID, P2PID: "test-p2p", CameraGroupings: groupingsJSON(idsByName, tc.wantGroupings)}}
			if !reflect.DeepEqual(sortedByID([]cameraJSON{created}), sortedByID(want)) {
				t.Errorf("Expected the created camera %+v, got %s", want, body)
			}
			// POST returns the camera in the shape GET lists it, so the two have to match.
			if !reflect.DeepEqual(sortedByID(listed), sortedByID([]cameraJSON{created})) {
				t.Errorf("Expected GET %s to list the camera POST returned, %s, got %s", RouteCameras, body, listBody)
			}
		})
	}
}

func TestPostCameraOfEachType(t *testing.T) {
	raySharpFields := `"p2p_id": "camera-1", "port": 8080, "ddns_id_server_addr": "ddns.example.com", "p2p_type": "tutk", "oem_type": "default", "protocol": "https"`
	credentials := `"username": "test-user", "password": "test-password"`
	tests := []struct {
		testName      string
		requestFields string
		wantFields    string
	}{
		{
			testName:      "raysharp",
			requestFields: `"type": "raysharp", ` + raySharpFields + `, ` + credentials,
			wantFields:    `"type": "raysharp", ` + raySharpFields,
		},
		{
			testName:      "dahua",
			requestFields: `"type": "dahua", "serial_number": "serial-1"`,
			wantFields:    `"type": "dahua", "serial_number": "serial-1"`,
		},
		{
			testName:      "dahua with raysharp fields",
			requestFields: `"type": "dahua", "serial_number": "serial-1", ` + raySharpFields + `, ` + credentials,
			wantFields:    `"type": "dahua", "serial_number": "serial-1"`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			tenantServer := newTenantTestServer(t)
			groupingID := createTestGrouping(t, tenantServer, "Building 1")

			requestBody := fmt.Sprintf(`{%s, "camera_grouping_ids": [%d]}`, tc.requestFields, groupingID)
			status, body := sendRequest(t, tenantServer, http.MethodPost, RouteCameras, requestBody)
			if status != http.StatusCreated {
				t.Fatalf("Expected status %d, got %d: %s", http.StatusCreated, status, body)
			}
			var created cameraJSON
			if err := json.Unmarshal(body, &created); err != nil {
				t.Fatalf("Failed to decode the created camera %s: %v", body, err)
			}

			want := fmt.Sprintf(`{"id": %d, %s, "camera_groupings": [{"id": %d, "name": "Building 1"}]}`, created.ID, tc.wantFields, groupingID)
			if !sameJSON(t, body, want) {
				t.Errorf("Expected the created camera %s, got %s", want, body)
			}
			if _, listBody := listTestCameras(t, tenantServer); !sameJSON(t, listBody, "["+want+"]") {
				t.Errorf("Expected GET %s to list only %s, got %s", RouteCameras, want, listBody)
			}
		})
	}
}

func TestPostInvalidCamera(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	// Every field that either type needs, so only the type is wrong in the cases that use them.
	fields := `"serial_number": "serial-1", "p2p_id": "camera-1", "port": 8080, "p2p_type": "tutk", "oem_type": "default", "protocol": "https", "username": "test-user", "password": "test-password"`
	tests := []struct {
		testName string
		body     string
	}{
		{testName: "missing type", body: `{` + fields + `}`},
		{testName: "unknown type", body: `{"type": "unknown", ` + fields + `}`},
		{testName: "missing serial_number", body: `{"type": "dahua"}`},
		{testName: "empty serial_number", body: `{"type": "dahua", "serial_number": ""}`},
	}

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			status, body := sendRequest(t, tenantServer, http.MethodPost, RouteCameras, tc.body)
			if status != http.StatusBadRequest {
				t.Fatalf("Expected status %d, got %d: %s", http.StatusBadRequest, status, body)
			}
			if got := codeFromErrorBody(t, body); got != "bad_request" {
				t.Errorf("Expected error code %q, got %s", "bad_request", body)
			}
		})
	}

	if cameras, body := listTestCameras(t, tenantServer); len(cameras) != 0 {
		t.Errorf("Expected no camera after the rejected requests, got %s", body)
	}
}

func TestPostCameraWithDuplicateP2PID(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	cameraID := createTestRaySharpCamera(t, tenantServer, "camera-1", nil)
	wantCameras, _ := listTestCameras(t, tenantServer)

	status, body := sendRequest(t, tenantServer, http.MethodPost, RouteCameras, addRaySharpCameraRequestBody(t, "camera-1", nil))
	if status != http.StatusConflict {
		t.Fatalf("Expected status %d, got %d: %s", http.StatusConflict, status, body)
	}
	if got := codeFromErrorBody(t, body); got != "camera_already_exists" {
		t.Errorf("Expected error code %q, got %s", "camera_already_exists", body)
	}
	if gotCameras, listBody := listTestCameras(t, tenantServer); !reflect.DeepEqual(sortedByID(gotCameras), sortedByID(wantCameras)) {
		t.Errorf("Expected the cameras to stay %+v after a rejected request, got %s", wantCameras, listBody)
	}

	// Removing the camera frees its P2P ID, so it can be added again.
	if status, body := sendRequest(t, tenantServer, http.MethodDelete, fmt.Sprintf("/cameras/%d", cameraID), ""); status != http.StatusOK {
		t.Fatalf("Failed to delete camera %d: status %d: %s", cameraID, status, body)
	}
	createTestRaySharpCamera(t, tenantServer, "camera-1", nil)
}

func TestPostCameraWithDuplicateSerialNumber(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	groupingID := createTestGrouping(t, tenantServer, "Building 1")
	cameraID := createTestDahuaCamera(t, tenantServer, "serial-1", []uint{groupingID})
	_, wantCameras := listTestCameras(t, tenantServer)

	status, body := sendRequest(t, tenantServer, http.MethodPost, RouteCameras, addDahuaCameraRequestBody(t, "serial-1", nil))
	if status != http.StatusConflict {
		t.Fatalf("Expected status %d, got %d: %s", http.StatusConflict, status, body)
	}
	if got := codeFromErrorBody(t, body); got != "camera_already_exists" {
		t.Errorf("Expected error code %q, got %s", "camera_already_exists", body)
	}
	if _, cameras := listTestCameras(t, tenantServer); !bytes.Equal(cameras, wantCameras) {
		t.Errorf("Expected the cameras to stay %s after a rejected request, got %s", wantCameras, cameras)
	}

	// Removing the camera frees its serial number. Adding it again makes a new camera, which doesn't
	// take over the removed one's groupings.
	if status, body := sendRequest(t, tenantServer, http.MethodDelete, fmt.Sprintf("/cameras/%d", cameraID), ""); status != http.StatusOK {
		t.Fatalf("Failed to delete camera %d: status %d: %s", cameraID, status, body)
	}
	newCameraID := createTestDahuaCamera(t, tenantServer, "serial-1", nil)
	if newCameraID == cameraID {
		t.Errorf("Expected a new camera ID, got the removed camera's %d", cameraID)
	}
	want := fmt.Sprintf(`[{"id": %d, "type": "dahua", "serial_number": "serial-1", "camera_groupings": []}]`, newCameraID)
	if _, cameras := listTestCameras(t, tenantServer); !sameJSON(t, cameras, want) {
		t.Errorf("Expected the cameras %s, got %s", want, cameras)
	}
}

func TestDeleteDahuaCamera(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	groupingID := createTestGrouping(t, tenantServer, "Building 1")
	cameraID := createTestDahuaCamera(t, tenantServer, "serial-1", []uint{groupingID})

	path := fmt.Sprintf("/cameras/%d", cameraID)
	if status, body := sendRequest(t, tenantServer, http.MethodDelete, path, ""); status != http.StatusOK {
		t.Fatalf("Expected status %d from DELETE %s, got %d: %s", http.StatusOK, path, status, body)
	}

	wantBodies := map[string]string{
		RouteCameras:         `[]`,
		RouteCameraGroupings: fmt.Sprintf(`[{"id": %d, "name": "Building 1", "cameras": []}]`, groupingID),
		RouteCamerasStatus:   `{}`,
	}
	for route, want := range wantBodies {
		status, body := sendRequest(t, tenantServer, http.MethodGet, route, "")
		if status != http.StatusOK || !sameJSON(t, body, want) {
			t.Errorf("Expected GET %s to return %s, got status %d: %s", route, want, status, body)
		}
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
		deletedP2PIDs []string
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
			deletedP2PIDs: []string{"camera-1"},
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
				cameraIDs[camera.p2pID] = createTestRaySharpCamera(t, tenantServer, camera.p2pID, groupingIDsFor(idsByName, camera.groupings))
			}
			for _, p2pID := range tc.deletedP2PIDs {
				if status, body := sendRequest(t, tenantServer, http.MethodDelete, fmt.Sprintf("/cameras/%d", cameraIDs[p2pID]), ""); status != http.StatusOK {
					t.Fatalf("Failed to delete camera %s: status %d: %s", p2pID, status, body)
				}
			}

			got, body := listTestCameras(t, tenantServer)
			want := make([]cameraJSON, 0, len(tc.want))
			for p2pID, groupings := range tc.want {
				want = append(want, cameraJSON{ID: cameraIDs[p2pID], P2PID: p2pID, CameraGroupings: groupingsJSON(idsByName, groupings)})
			}
			// DeepEqual tells an empty slice from nil, so this also checks that empty lists are [] and
			// not null.
			if !reflect.DeepEqual(sortedByID(got), sortedByID(want)) {
				t.Errorf("Expected cameras %+v, got response %s", sortedByID(want), body)
			}
		})
	}
}

func TestListsWithBothCameraTypes(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	groupingID := createTestGrouping(t, tenantServer, "Building 1")
	raySharpID := createTestRaySharpCamera(t, tenantServer, "camera-1", []uint{groupingID})
	dahuaID := createTestDahuaCamera(t, tenantServer, "serial-1", []uint{groupingID})

	_, camerasBody := listTestCameras(t, tenantServer)
	var cameras []json.RawMessage
	if err := json.Unmarshal(camerasBody, &cameras); err != nil {
		t.Fatalf("Failed to decode the cameras %s: %v", camerasBody, err)
	}
	status, groupingsBody := sendRequest(t, tenantServer, http.MethodGet, RouteCameraGroupings, "")
	if status != http.StatusOK {
		t.Fatalf("Expected status %d from GET %s, got %d: %s", http.StatusOK, RouteCameraGroupings, status, groupingsBody)
	}
	var groupings []cameraGroupingJSON
	if err := json.Unmarshal(groupingsBody, &groupings); err != nil {
		t.Fatalf("Failed to decode the groupings %s: %v", groupingsBody, err)
	}
	if len(cameras) != 2 || len(groupings) != 1 || len(groupings[0].Cameras) != 2 {
		t.Fatalf("Expected 2 cameras and one grouping with both, got %s and %s", camerasBody, groupingsBody)
	}

	for _, fields := range []string{
		fmt.Sprintf(`"id": %d, "type": "raysharp", "p2p_id": "camera-1", "port": 8080, "ddns_id_server_addr": "", "p2p_type": "tutk", "oem_type": "default", "protocol": "https"`, raySharpID),
		fmt.Sprintf(`"id": %d, "type": "dahua", "serial_number": "serial-1"`, dahuaID),
	} {
		// Each camera can be anywhere in the lists, because their order isn't part of the contract.
		want := fmt.Sprintf(`{%s, "camera_groupings": [{"id": %d, "name": "Building 1"}]}`, fields, groupingID)
		if !slices.ContainsFunc(cameras, func(camera json.RawMessage) bool { return sameJSON(t, camera, want) }) {
			t.Errorf("Expected GET %s to list %s, got %s", RouteCameras, want, camerasBody)
		}
		wantInGrouping := "{" + fields + "}"
		if !slices.ContainsFunc(groupings[0].Cameras, func(camera json.RawMessage) bool { return sameJSON(t, camera, wantInGrouping) }) {
			t.Errorf("Expected GET %s to list %s, got %s", RouteCameraGroupings, wantInGrouping, groupingsBody)
		}
	}
}

func TestGetCamerasStatus(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	cameraIDs := []uint{
		createTestRaySharpCamera(t, tenantServer, "camera-1", nil),
		createTestDahuaCamera(t, tenantServer, "serial-1", nil),
	}

	status, body := sendRequest(t, tenantServer, http.MethodGet, RouteCamerasStatus, "")
	if status != http.StatusOK {
		t.Fatalf("Expected status %d from GET %s, got %d: %s", http.StatusOK, RouteCamerasStatus, status, body)
	}
	// A map rather than a struct, because decoding into a struct ignores the case of the keys.
	var statuses map[uint]map[string]any
	if err := json.Unmarshal(body, &statuses); err != nil {
		t.Fatalf("Failed to decode the statuses %s: %v", body, err)
	}
	for _, cameraID := range cameraIDs {
		cameraStatus := statuses[cameraID]
		if got := cameraStatus["camera_id"]; got != float64(cameraID) {
			t.Errorf("Expected camera_id %d, got %s", cameraID, body)
		}
		if got := cameraStatus["state"]; got != "unknown" {
			t.Errorf("Expected a camera without a fetch to have the state %q, got %s", "unknown", body)
		}
		lastUpdated, _ := cameraStatus["last_updated"].(string)
		if _, err := time.Parse(time.RFC3339, lastUpdated); err != nil {
			t.Errorf("Expected last_updated to be a timestamp, got %s", body)
		}
	}
}

func TestPatchCamera(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	cameraID := createTestRaySharpCamera(t, tenantServer, "camera-1", nil)
	otherCameraID := createTestRaySharpCamera(t, tenantServer, "camera-2", nil)

	path := fmt.Sprintf("/cameras/%d", cameraID)
	if status, body := sendRequest(t, tenantServer, http.MethodPatch, path, `{"record": {"port": 9090}}`); status != http.StatusOK {
		t.Fatalf("Expected status %d from PATCH %s, got %d: %s", http.StatusOK, path, status, body)
	}

	wantPorts := map[uint]int{cameraID: 9090, otherCameraID: 8080}
	if gotPorts := listTestCameraPorts(t, tenantServer); !maps.Equal(gotPorts, wantPorts) {
		t.Errorf("Expected ports by camera ID %v, got %v", wantPorts, gotPorts)
	}
}

func TestPatchCameraWithEmptyRequiredSetting(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	path := fmt.Sprintf("/cameras/%d", createTestRaySharpCamera(t, tenantServer, "camera-1", nil))
	_, wantCameras := listTestCameras(t, tenantServer)

	for _, setting := range []string{"p2p_type", "oem_type", "protocol"} {
		t.Run(setting, func(t *testing.T) {
			status, body := sendRequest(t, tenantServer, http.MethodPatch, path, fmt.Sprintf(`{"record": {"port": 9090, %q: ""}}`, setting))
			if status != http.StatusBadRequest {
				t.Fatalf("Expected status %d from PATCH %s, got %d: %s", http.StatusBadRequest, path, status, body)
			}
			if got := codeFromErrorBody(t, body); got != "bad_request" {
				t.Errorf("Expected error code %q, got %s", "bad_request", body)
			}
		})
	}

	if _, cameras := listTestCameras(t, tenantServer); !bytes.Equal(cameras, wantCameras) {
		t.Errorf("Expected cameras %s, got %s", wantCameras, cameras)
	}
}

func TestPatchCameraWithGroupings(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	building1 := createTestGrouping(t, tenantServer, "Building 1")
	building2 := createTestGrouping(t, tenantServer, "Building 2")
	building3 := createTestGrouping(t, tenantServer, "Building 3")
	demolished := createTestGrouping(t, tenantServer, "Demolished")
	deleteTestGrouping(t, tenantServer, demolished)
	// No grouping has an ID above the last one created, so this one is unknown.
	unknown := demolished + 1

	// Every case changes a new camera that starts on port 8080 in these groupings.
	startGroupingIDs := []uint{building1, building2}
	createTestRaySharpCamera(t, tenantServer, "other-camera", startGroupingIDs)

	tests := []struct {
		testName        string
		body            string
		wantStatus      int
		wantCode        string
		wantGroupingIDs []uint
		wantPort        int
	}{
		{testName: "different groupings", body: fmt.Sprintf(`{"camera_grouping_ids": [%d, %d]}`, building2, building3), wantStatus: http.StatusOK, wantGroupingIDs: []uint{building2, building3}, wantPort: 8080},
		{testName: "repeated grouping", body: fmt.Sprintf(`{"camera_grouping_ids": [%d, %d]}`, building3, building3), wantStatus: http.StatusOK, wantGroupingIDs: []uint{building3}, wantPort: 8080},
		{testName: "empty list", body: `{"camera_grouping_ids": []}`, wantStatus: http.StatusOK, wantPort: 8080},
		{testName: "groupings and settings", body: fmt.Sprintf(`{"camera_grouping_ids": [%d], "record": {"port": 9090}}`, building3), wantStatus: http.StatusOK, wantGroupingIDs: []uint{building3}, wantPort: 9090},
		{testName: "settings without camera_grouping_ids", body: `{"record": {"port": 9090}}`, wantStatus: http.StatusOK, wantGroupingIDs: startGroupingIDs, wantPort: 9090},
		{testName: "settings with null camera_grouping_ids", body: `{"camera_grouping_ids": null, "record": {"port": 9090}}`, wantStatus: http.StatusOK, wantGroupingIDs: startGroupingIDs, wantPort: 9090},
		{testName: "unknown grouping", body: fmt.Sprintf(`{"camera_grouping_ids": [%d]}`, unknown), wantStatus: http.StatusBadRequest, wantCode: "camera_grouping_not_found", wantGroupingIDs: startGroupingIDs, wantPort: 8080},
		{testName: "unknown grouping with a valid one and settings", body: fmt.Sprintf(`{"camera_grouping_ids": [%d, %d], "record": {"port": 9090}}`, building3, unknown), wantStatus: http.StatusBadRequest, wantCode: "camera_grouping_not_found", wantGroupingIDs: startGroupingIDs, wantPort: 8080},
		{testName: "deleted grouping", body: fmt.Sprintf(`{"camera_grouping_ids": [%d]}`, demolished), wantStatus: http.StatusBadRequest, wantCode: "camera_grouping_not_found", wantGroupingIDs: startGroupingIDs, wantPort: 8080},
		{testName: "deleted grouping with a valid one and settings", body: fmt.Sprintf(`{"camera_grouping_ids": [%d, %d], "record": {"port": 9090}}`, building3, demolished), wantStatus: http.StatusBadRequest, wantCode: "camera_grouping_not_found", wantGroupingIDs: startGroupingIDs, wantPort: 8080},
	}

	for i, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			cameraID := createTestRaySharpCamera(t, tenantServer, fmt.Sprintf("camera-%d", i), startGroupingIDs)
			// The tenant's other cameras have to stay as they were.
			wantGroupingIDs := listTestCameraGroupingIDs(t, tenantServer)
			wantGroupingIDs[cameraID] = tc.wantGroupingIDs
			wantPorts := listTestCameraPorts(t, tenantServer)
			wantPorts[cameraID] = tc.wantPort

			status, body := sendRequest(t, tenantServer, http.MethodPatch, fmt.Sprintf("/cameras/%d", cameraID), tc.body)
			if status != tc.wantStatus {
				t.Errorf("Expected status %d, got %d: %s", tc.wantStatus, status, body)
			} else if tc.wantCode != "" && codeFromErrorBody(t, body) != tc.wantCode {
				t.Errorf("Expected error code %q, got %s", tc.wantCode, body)
			}

			if gotGroupingIDs := listTestCameraGroupingIDs(t, tenantServer); !maps.EqualFunc(gotGroupingIDs, wantGroupingIDs, slices.Equal) {
				t.Errorf("Expected grouping IDs by camera ID %v, got %v", wantGroupingIDs, gotGroupingIDs)
			}
			if gotPorts := listTestCameraPorts(t, tenantServer); !maps.Equal(gotPorts, wantPorts) {
				t.Errorf("Expected ports by camera ID %v, got %v", wantPorts, gotPorts)
			}
		})
	}
}

func TestCameraPortRange(t *testing.T) {
	tests := []struct {
		port  int
		valid bool
	}{
		{port: -1},
		{port: 0},
		{port: 1, valid: true},
		{port: 65535, valid: true},
		{port: 65536},
	}

	for _, tc := range tests {
		t.Run(fmt.Sprintf("POST port %d", tc.port), func(t *testing.T) {
			tenantServer := newTenantTestServer(t)
			requestBody := fmt.Sprintf(`{"type": "raysharp", "p2p_id": "test-p2p", "port": %d, "p2p_type": "tutk", "oem_type": "default", "protocol": "https", "username": "test-user", "password": "test-password"}`, tc.port)
			wantStatus := http.StatusBadRequest
			var wantPorts []int
			if tc.valid {
				wantStatus = http.StatusCreated
				wantPorts = []int{tc.port}
			}

			status, body := sendRequest(t, tenantServer, http.MethodPost, RouteCameras, requestBody)
			if status != wantStatus {
				t.Errorf("Expected status %d, got %d: %s", wantStatus, status, body)
			} else if !tc.valid && codeFromErrorBody(t, body) != "bad_request" {
				t.Errorf("Expected error code %q, got %s", "bad_request", body)
			}
			if gotPorts := slices.Collect(maps.Values(listTestCameraPorts(t, tenantServer))); !slices.Equal(gotPorts, wantPorts) {
				t.Errorf("Expected cameras with ports %v, got %v", wantPorts, gotPorts)
			}
		})

		t.Run(fmt.Sprintf("PATCH port %d", tc.port), func(t *testing.T) {
			tenantServer := newTenantTestServer(t)
			cameraID := createTestRaySharpCamera(t, tenantServer, "test-p2p", nil)
			wantStatus := http.StatusBadRequest
			wantPorts := listTestCameraPorts(t, tenantServer)
			if tc.valid {
				wantStatus = http.StatusOK
				wantPorts = map[uint]int{cameraID: tc.port}
			}

			status, body := sendRequest(t, tenantServer, http.MethodPatch, fmt.Sprintf("/cameras/%d", cameraID), fmt.Sprintf(`{"record": {"port": %d}}`, tc.port))
			if status != wantStatus {
				t.Errorf("Expected status %d, got %d: %s", wantStatus, status, body)
			} else if !tc.valid && codeFromErrorBody(t, body) != "bad_request" {
				t.Errorf("Expected error code %q, got %s", "bad_request", body)
			}
			if gotPorts := listTestCameraPorts(t, tenantServer); !maps.Equal(gotPorts, wantPorts) {
				t.Errorf("Expected ports by camera ID %v, got %v", wantPorts, gotPorts)
			}
		})
	}
}

func TestPostCameraActivityBackfills(t *testing.T) {
	tests := []struct {
		testName   string
		outcome    *cameraproxy.CameraSummary
		wantStatus int
		wantCode   string
	}{
		{testName: "camera unreachable", outcome: &cameraproxy.CameraSummary{ConnectionError: "connection timed out"}, wantStatus: http.StatusBadGateway, wantCode: "camera_connection_failed"},
		{testName: "every fetch failed", outcome: &cameraproxy.CameraSummary{FetchErrors: []string{"fetch timed out"}}, wantStatus: http.StatusBadGateway, wantCode: "camera_fetch_failed"},
		// The days whose fetch failed stay missing, and a later backfill or scheduler run fetches them.
		{testName: "some fetches failed", outcome: &cameraproxy.CameraSummary{FetchErrors: []string{"fetch timed out"}, SuccessfulFetches: 1}, wantStatus: http.StatusOK},
		{testName: "every fetch succeeded", outcome: &cameraproxy.CameraSummary{SuccessfulFetches: 2}, wantStatus: http.StatusOK},
		{testName: "nothing to fetch", outcome: &cameraproxy.CameraSummary{}, wantStatus: http.StatusOK},
		// The fetch reports every camera it's given, so this is a bug, and the backfill mustn't claim success.
		{testName: "camera missing from the fetch's report", wantStatus: http.StatusInternalServerError, wantCode: "internal"},
	}
	backfillBody := `{"start_date": "2025-01-01", "end_date": "2025-01-08", "detection_type": "Person"}`

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			tenantServer := newTenantTestServerWithFetcher(t, cameraOutcomeFetcher{outcome: tc.outcome})
			path := fmt.Sprintf("/cameras/%d/activity-backfills", createTestRaySharpCamera(t, tenantServer, "test-p2p", nil))

			status, body := sendRequest(t, tenantServer, http.MethodPost, path, backfillBody)
			if status != tc.wantStatus {
				t.Fatalf("Expected status %d, got %d: %s", tc.wantStatus, status, body)
			}
			if tc.wantCode != "" {
				if got := codeFromErrorBody(t, body); got != tc.wantCode {
					t.Errorf("Expected error code %q, got %s", tc.wantCode, body)
				}
			}
		})
	}
}

func TestGetCameraGroupingDailyActivity(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	groupingID := createTestGrouping(t, tenantServer, "Building 1")

	path := fmt.Sprintf("/camera-groupings/%d/daily-activity?start_date=2025-01-01&end_date=2025-01-08", groupingID)
	status, body := sendRequest(t, tenantServer, http.MethodGet, path, "")
	if status != http.StatusOK {
		t.Fatalf("Expected status %d from GET %s, got %d: %s", http.StatusOK, path, status, body)
	}
	var activity struct {
		DetectionTypes []json.RawMessage `json:"detection_types"`
	}
	if err := json.Unmarshal(body, &activity); err != nil {
		t.Fatalf("Failed to decode the activity %s: %v", body, err)
	}
	// A grouping without cameras has no activity, which the response lists as [] rather than null.
	if activity.DetectionTypes == nil || len(activity.DetectionTypes) != 0 {
		t.Errorf("Expected no activity, got %s", body)
	}
}

func TestGetMissingCameraGroupingDailyActivity(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	deletedGroupingID := createTestGrouping(t, tenantServer, "Demolished")
	deleteTestGrouping(t, tenantServer, deletedGroupingID)

	tests := []struct {
		testName   string
		groupingID uint
	}{
		// No grouping has an ID above the only one created, so this one is unknown.
		{testName: "unknown grouping", groupingID: deletedGroupingID + 1},
		{testName: "deleted grouping", groupingID: deletedGroupingID},
	}
	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			path := fmt.Sprintf("/camera-groupings/%d/daily-activity?start_date=2025-01-01&end_date=2025-01-08", tc.groupingID)
			status, body := sendRequest(t, tenantServer, http.MethodGet, path, "")
			if status != http.StatusNotFound {
				t.Fatalf("Expected status %d from GET %s, got %d: %s", http.StatusNotFound, path, status, body)
			}
			if got := codeFromErrorBody(t, body); got != "not_found" {
				t.Errorf("Expected error code %q, got %s", "not_found", body)
			}
		})
	}
}

func TestDeleteCameraGrouping(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	keptGroupingID := createTestGrouping(t, tenantServer, "Building 1")
	deletedGroupingID := createTestGrouping(t, tenantServer, "Demolished")
	sharedCameraID := createTestRaySharpCamera(t, tenantServer, "camera-1", []uint{keptGroupingID, deletedGroupingID})
	otherCameraID := createTestRaySharpCamera(t, tenantServer, "camera-2", []uint{deletedGroupingID})
	// A deleted camera keeps its rows in camera_camera_grouping, and they mustn't block the delete.
	deletedCameraID := createTestRaySharpCamera(t, tenantServer, "camera-3", []uint{deletedGroupingID})
	if status, body := sendRequest(t, tenantServer, http.MethodDelete, fmt.Sprintf("/cameras/%d", deletedCameraID), ""); status != http.StatusOK {
		t.Fatalf("Failed to delete camera %d: status %d: %s", deletedCameraID, status, body)
	}
	hourlyCounts := slices.Repeat([]int32{1}, 24)
	testutils.InsertDailyCrossCounts(t, tenantServer.storageLayer.TenantStore, tenantServer.tenantID, []models.CameraDailyCrossCount{{
		CameraDailyCrossCountKey: models.CameraDailyCrossCountKey{
			CameraID:      sharedCameraID,
			Date:          civil.Date{Year: 2025, Month: time.January, Day: 1},
			CrossType:     models.CrossTypeIn,
			DetectionType: models.DetectionTypePerson,
		},
		HourlyData: hourlyCounts,
	}})

	deleteTestGrouping(t, tenantServer, deletedGroupingID)

	wantNames := map[uint]string{keptGroupingID: "Building 1"}
	if gotNames := listTestGroupingNames(t, tenantServer); !maps.Equal(gotNames, wantNames) {
		t.Errorf("Expected names by grouping ID %v, got %v", wantNames, gotNames)
	}
	wantCameras := []cameraJSON{
		{ID: sharedCameraID, P2PID: "camera-1", CameraGroupings: []groupingJSON{{ID: keptGroupingID, Name: "Building 1"}}},
		{ID: otherCameraID, P2PID: "camera-2", CameraGroupings: []groupingJSON{}},
	}
	if gotCameras, body := listTestCameras(t, tenantServer); !reflect.DeepEqual(sortedByID(gotCameras), sortedByID(wantCameras)) {
		t.Errorf("Expected cameras %+v, got %s", wantCameras, body)
	}

	// Clients read counts per grouping, so camera-1's are checked through the grouping it's still in.
	path := fmt.Sprintf("/camera-groupings/%d/daily-activity?start_date=2025-01-01&end_date=2025-01-02", keptGroupingID)
	status, body := sendRequest(t, tenantServer, http.MethodGet, path, "")
	if status != http.StatusOK {
		t.Fatalf("Expected status %d from GET %s, got %d: %s", http.StatusOK, path, status, body)
	}
	type cameraDayActivity struct {
		CameraID   uint    `json:"camera_id"`
		Date       string  `json:"date"`
		HourlyData []int32 `json:"hourly_data"`
	}
	type crossTypeActivity struct {
		CrossType       string              `json:"cross_type"`
		DailyActivities []cameraDayActivity `json:"daily_activities"`
	}
	type detectionTypeActivity struct {
		DetectionType string              `json:"detection_type"`
		CrossTypes    []crossTypeActivity `json:"cross_types"`
	}
	var activity struct {
		DetectionTypes []detectionTypeActivity `json:"detection_types"`
	}
	if err := json.Unmarshal(body, &activity); err != nil {
		t.Fatalf("Failed to decode the activity %s: %v", body, err)
	}
	wantActivity := []detectionTypeActivity{{
		DetectionType: "Person",
		CrossTypes: []crossTypeActivity{{
			CrossType:       "Cross In",
			DailyActivities: []cameraDayActivity{{CameraID: sharedCameraID, Date: "2025-01-01", HourlyData: hourlyCounts}},
		}},
	}}
	if !reflect.DeepEqual(activity.DetectionTypes, wantActivity) {
		t.Errorf("Expected camera-1 to keep its counts %+v, got %s", wantActivity, body)
	}
}

func TestDeleteMissingCameraGrouping(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	deletedGroupingID := createTestGrouping(t, tenantServer, "Demolished")
	// A route that doesn't exist gets the same 404 as a missing grouping, so the 200 here shows that
	// the 404s below are about the grouping.
	deleteTestGrouping(t, tenantServer, deletedGroupingID)

	tests := []struct {
		testName   string
		groupingID uint
	}{
		{testName: "deleted grouping", groupingID: deletedGroupingID},
		// No grouping has an ID above the only one created, so this one is unknown.
		{testName: "unknown grouping", groupingID: deletedGroupingID + 1},
	}
	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			path := fmt.Sprintf("/camera-groupings/%d", tc.groupingID)
			status, body := sendRequest(t, tenantServer, http.MethodDelete, path, "")
			if status != http.StatusNotFound {
				t.Fatalf("Expected status %d from DELETE %s, got %d: %s", http.StatusNotFound, path, status, body)
			}
			if got := codeFromErrorBody(t, body); got != "not_found" {
				t.Errorf("Expected error code %q, got %s", "not_found", body)
			}
		})
	}
}

func TestCameraRoutesRejectInvalidPathIDs(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	backfillBody := `{"start_date": "2025-01-01", "end_date": "2025-01-08", "detection_type": "Person"}`

	// The last ID is one more than the largest uint64.
	for _, id := range []string{"abc", "-1", "1.5", "18446744073709551616"} {
		requests := []struct {
			method string
			path   string
			body   string
		}{
			{method: http.MethodDelete, path: "/cameras/" + id},
			{method: http.MethodPatch, path: "/cameras/" + id, body: `{"record": {"port": 9090}}`},
			{method: http.MethodPost, path: "/cameras/" + id + "/activity-backfills", body: backfillBody},
			{method: http.MethodPatch, path: "/camera-groupings/" + id, body: `{"name": "Building 2"}`},
			{method: http.MethodGet, path: "/camera-groupings/" + id + "/daily-activity?start_date=2025-01-01&end_date=2025-01-08"},
			{method: http.MethodDelete, path: "/camera-groupings/" + id},
		}
		for _, req := range requests {
			t.Run(req.method+" "+req.path, func(t *testing.T) {
				if status, body := sendRequest(t, tenantServer, req.method, req.path, req.body); status != http.StatusBadRequest {
					t.Errorf("Expected status %d, got %d: %s", http.StatusBadRequest, status, body)
				}
			})
		}
	}
}

func TestCameraRoutesReturnNotFoundForMissingCameras(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	deletedCameraID := createTestRaySharpCamera(t, tenantServer, "camera-1", nil)
	if status, body := sendRequest(t, tenantServer, http.MethodDelete, fmt.Sprintf("/cameras/%d", deletedCameraID), ""); status != http.StatusOK {
		t.Fatalf("Failed to delete camera %d: status %d: %s", deletedCameraID, status, body)
	}
	// No camera has an ID above the only one created, so this one is unknown.
	unknownCameraID := deletedCameraID + 1
	backfillBody := `{"start_date": "2025-01-01", "end_date": "2025-01-08", "detection_type": "Person"}`

	for _, id := range []uint{deletedCameraID, unknownCameraID} {
		requests := []struct {
			method string
			path   string
			body   string
		}{
			{method: http.MethodDelete, path: fmt.Sprintf("/cameras/%d", id)},
			{method: http.MethodPatch, path: fmt.Sprintf("/cameras/%d", id), body: `{"record": {"port": 9090}}`},
			{method: http.MethodPatch, path: fmt.Sprintf("/cameras/%d", id), body: `{"camera_grouping_ids": []}`},
			{method: http.MethodPost, path: fmt.Sprintf("/cameras/%d/activity-backfills", id), body: backfillBody},
		}
		for _, req := range requests {
			t.Run(req.method+" "+req.path, func(t *testing.T) {
				if status, body := sendRequest(t, tenantServer, req.method, req.path, req.body); status != http.StatusNotFound {
					t.Errorf("Expected status %d, got %d: %s", http.StatusNotFound, status, body)
				}
			})
		}
	}
}

// tenantResponse holds the tenant fields the tests check.
type tenantResponse struct {
	ID                  uuid.UUID `json:"id"`
	Name                string    `json:"name"`
	ClerkOrganizationID *string   `json:"clerk_organization_id"`
	InitialInvitationID *string   `json:"initial_invitation_id"`
}

func decodeTenant(t *testing.T, body []byte) tenantResponse {
	t.Helper()
	var tenant tenantResponse
	if err := json.Unmarshal(body, &tenant); err != nil {
		t.Fatalf("Failed to decode the tenant %s: %v", body, err)
	}
	return tenant
}

// createTestTenant and listTestTenants need a system admin caller.
func createTestTenant(t *testing.T, tenantServer tenantTestServer, name string) uuid.UUID {
	t.Helper()
	status, body := sendRequest(t, tenantServer, http.MethodPost, RouteTenants, fmt.Sprintf(`{"name": %q}`, name))
	if status != http.StatusCreated {
		t.Fatalf("Failed to create tenant %q: status %d: %s", name, status, body)
	}
	return decodeTenant(t, body).ID
}

func listTestTenants(t *testing.T, tenantServer tenantTestServer) map[uuid.UUID]tenantResponse {
	t.Helper()
	status, body := sendRequest(t, tenantServer, http.MethodGet, RouteTenants, "")
	if status != http.StatusOK {
		t.Fatalf("Expected status %d from GET %s, got %d: %s", http.StatusOK, RouteTenants, status, body)
	}
	var listed []tenantResponse
	if err := json.Unmarshal(body, &listed); err != nil {
		t.Fatalf("Failed to decode the tenants %s: %v", body, err)
	}
	tenants := map[uuid.UUID]tenantResponse{}
	for _, tenant := range listed {
		tenants[tenant.ID] = tenant
	}
	return tenants
}

func TestPostTenants(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	tenantServer.setCaller(&auth.UserAuthInformation{IsSystemAdmin: true})

	status, body := sendRequest(t, tenantServer, http.MethodPost, RouteTenants, `{"name": "Acme Retail"}`)
	if status != http.StatusCreated {
		t.Fatalf("Expected status %d from POST %s, got %d: %s", http.StatusCreated, RouteTenants, status, body)
	}
	created := decodeTenant(t, body)
	if created.ID == uuid.Nil || created.Name != "Acme Retail" || created.ClerkOrganizationID != nil || created.InitialInvitationID != nil {
		t.Errorf("Expected tenant %q with an id, and null for its organization and invitation, got %s", "Acme Retail", body)
	}
	if got := listTestTenants(t, tenantServer)[created.ID]; !reflect.DeepEqual(got, created) {
		t.Errorf("Expected GET %s to list the tenant as POST returned it, %s, got %+v", RouteTenants, body, got)
	}

	if status, body := sendRequest(t, tenantServer, http.MethodPost, RouteTenants, `{}`); status != http.StatusBadRequest {
		t.Errorf("Expected status %d from POST %s without a name, got %d: %s", http.StatusBadRequest, RouteTenants, status, body)
	}
}

func TestGetOrganizationTenant(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	// Every org a test links to a tenant gets a new UUID in its ID, so no tenant is linked to this one.
	unlinkedOrgID := "org_" + uuid.NewString()

	tests := []struct {
		testName   string
		caller     *auth.UserAuthInformation
		clerkOrgID string
		wantStatus int
	}{
		{testName: "member of the organization", caller: &auth.UserAuthInformation{ClerkOrganizationIDs: []string{tenantServer.clerkOrgID}}, clerkOrgID: tenantServer.clerkOrgID, wantStatus: http.StatusOK},
		{testName: "member of a different organization", caller: &auth.UserAuthInformation{ClerkOrganizationIDs: []string{unlinkedOrgID}}, clerkOrgID: tenantServer.clerkOrgID, wantStatus: http.StatusForbidden},
		{testName: "organization without a tenant", caller: &auth.UserAuthInformation{IsSystemAdmin: true}, clerkOrgID: unlinkedOrgID, wantStatus: http.StatusNotFound},
	}

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			tenantServer.setCaller(tc.caller)
			path := fmt.Sprintf("/organizations/%s/tenant", tc.clerkOrgID)
			status, body := sendRequest(t, tenantServer, http.MethodGet, path, "")
			if status != tc.wantStatus {
				t.Fatalf("Expected status %d from GET %s, got %d: %s", tc.wantStatus, path, status, body)
			}
			if tc.wantStatus != http.StatusOK {
				return
			}
			if got := decodeTenant(t, body).ID; got != tenantServer.tenantID {
				t.Errorf("Expected tenant %s, got %s", tenantServer.tenantID, got)
			}
		})
	}
}

func TestInitialInvitation(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	tenantServer.setCaller(&auth.UserAuthInformation{IsSystemAdmin: true})
	invitedTenantID := createTestTenant(t, tenantServer, "Invited tenant")
	path := fmt.Sprintf("/tenants/%s/initial-invitation", invitedTenantID)

	// A tenant has at most one initial invitation, so the 201 below also shows that these requests created none.
	for _, email := range []string{"not-an-address", "Alice <alice@example.com>", "<alice@example.com>"} {
		t.Run(email, func(t *testing.T) {
			status, body := sendRequest(t, tenantServer, http.MethodPost, path, fmt.Sprintf(`{"email": %q}`, email))
			if status != http.StatusBadRequest {
				t.Fatalf("Expected status %d from POST %s, got %d: %s", http.StatusBadRequest, path, status, body)
			}
			if got := codeFromErrorBody(t, body); got != "bad_request" {
				t.Errorf("Expected error code %q, got %s", "bad_request", body)
			}
		})
	}

	// sendRequest names tenantServer's own tenant in X-Tenant-ID, so these requests also check that
	// the route acts on the tenant in the path instead.
	if status, body := sendRequest(t, tenantServer, http.MethodPost, path, `{"email": "first.user@example.com"}`); status != http.StatusCreated {
		t.Fatalf("Expected status %d from POST %s, got %d: %s", http.StatusCreated, path, status, body)
	}
	tenants := listTestTenants(t, tenantServer)
	if tenants[invitedTenantID].InitialInvitationID == nil {
		t.Errorf("Expected tenant %s to have an initial invitation, got none", invitedTenantID)
	}
	if got := tenants[tenantServer.tenantID].InitialInvitationID; got != nil {
		t.Errorf("Expected the tenant in X-Tenant-ID to have no initial invitation, got %q", *got)
	}

	if status, body := sendRequest(t, tenantServer, http.MethodDelete, path, ""); status != http.StatusOK {
		t.Fatalf("Expected status %d from DELETE %s, got %d: %s", http.StatusOK, path, status, body)
	}
	if got := listTestTenants(t, tenantServer)[invitedTenantID].InitialInvitationID; got != nil {
		t.Errorf("Expected the initial invitation to be revoked, got %q", *got)
	}
}

func TestSecondInitialInvitation(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	tenantServer.setCaller(&auth.UserAuthInformation{IsSystemAdmin: true})
	// The mock's default returns the same invitation ID every time, which would hide a replaced invitation.
	tenantServer.authService.SendOrgCreationInviteFunc = func(ctx context.Context, emailAddress string, tenantID uuid.UUID) (string, error) {
		return "inv_" + uuid.NewString(), nil
	}
	tenantID := createTestTenant(t, tenantServer, "Invited tenant")
	path := fmt.Sprintf("/tenants/%s/initial-invitation", tenantID)

	if status, body := sendRequest(t, tenantServer, http.MethodPost, path, `{"email": "first.user@example.com"}`); status != http.StatusCreated {
		t.Fatalf("Expected status %d from POST %s, got %d: %s", http.StatusCreated, path, status, body)
	}
	wantInvitationID := listTestTenants(t, tenantServer)[tenantID].InitialInvitationID

	status, body := sendRequest(t, tenantServer, http.MethodPost, path, `{"email": "second.user@example.com"}`)
	if status != http.StatusConflict {
		t.Fatalf("Expected status %d from a second POST %s, got %d: %s", http.StatusConflict, path, status, body)
	}
	if got := codeFromErrorBody(t, body); got != "initial_invitation_already_exists" {
		t.Errorf("Expected error code %q, got %s", "initial_invitation_already_exists", body)
	}
	if got := listTestTenants(t, tenantServer)[tenantID].InitialInvitationID; !reflect.DeepEqual(got, wantInvitationID) {
		t.Error("Expected the rejected request to leave the initial invitation unchanged")
	}

	// Revoking the invitation makes room for another one.
	if status, body := sendRequest(t, tenantServer, http.MethodDelete, path, ""); status != http.StatusOK {
		t.Fatalf("Expected status %d from DELETE %s, got %d: %s", http.StatusOK, path, status, body)
	}
	if status, body := sendRequest(t, tenantServer, http.MethodPost, path, `{"email": "second.user@example.com"}`); status != http.StatusCreated {
		t.Errorf("Expected status %d from POST %s after revoking, got %d: %s", http.StatusCreated, path, status, body)
	}
}

func TestRevokeMissingInitialInvitation(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	tenantServer.setCaller(&auth.UserAuthInformation{IsSystemAdmin: true})
	tenantID := createTestTenant(t, tenantServer, "Uninvited tenant")
	path := fmt.Sprintf("/tenants/%s/initial-invitation", tenantID)

	checkNotFound := func(t *testing.T) {
		t.Helper()
		status, body := sendRequest(t, tenantServer, http.MethodDelete, path, "")
		if status != http.StatusNotFound {
			t.Fatalf("Expected status %d from DELETE %s, got %d: %s", http.StatusNotFound, path, status, body)
		}
		if got := codeFromErrorBody(t, body); got != "not_found" {
			t.Errorf("Expected error code %q, got %s", "not_found", body)
		}
	}

	t.Run("never sent", checkNotFound)

	if status, body := sendRequest(t, tenantServer, http.MethodPost, path, `{"email": "first.user@example.com"}`); status != http.StatusCreated {
		t.Fatalf("Expected status %d from POST %s, got %d: %s", http.StatusCreated, path, status, body)
	}
	if status, body := sendRequest(t, tenantServer, http.MethodDelete, path, ""); status != http.StatusOK {
		t.Fatalf("Expected status %d from DELETE %s, got %d: %s", http.StatusOK, path, status, body)
	}
	t.Run("already revoked", checkNotFound)
}

func TestCreateOrganization(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	tenantServer.setCaller(&auth.UserAuthInformation{IsSystemAdmin: true})
	invitedTenantID := createTestTenant(t, tenantServer, "Invited tenant")
	otherTenantID := createTestTenant(t, tenantServer, "Other tenant")

	invitedTenant := invitedTenantID.String()
	tenantServer.setCaller(&auth.UserAuthInformation{
		ClerkUserID:    "user_invited",
		PublicMetadata: auth.UserPublicMetadata{CanCreateOrgForTenant: &invitedTenant},
	})

	// Both requests name the other tenant in X-Tenant-ID, so the results show which one the route
	// acted on.
	rejectedPath := fmt.Sprintf("/tenants/%s/organization", otherTenantID)
	if status, body := sendRequestWithTenantHeader(t, tenantServer, http.MethodPost, rejectedPath, "", invitedTenantID); status != http.StatusForbidden {
		t.Errorf("Expected status %d from POST %s for a tenant the user wasn't invited to, got %d: %s", http.StatusForbidden, rejectedPath, status, body)
	}

	path := fmt.Sprintf("/tenants/%s/organization", invitedTenantID)
	status, body := sendRequestWithTenantHeader(t, tenantServer, http.MethodPost, path, "", otherTenantID)
	if status != http.StatusCreated {
		t.Fatalf("Expected status %d from POST %s, got %d: %s", http.StatusCreated, path, status, body)
	}
	var created struct {
		ClerkOrganizationID string `json:"clerk_organization_id"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatalf("Failed to decode the created organization %s: %v", body, err)
	}
	if created.ClerkOrganizationID == "" {
		t.Fatalf("Expected the response to name the created organization, got %s", body)
	}

	tenantServer.setCaller(&auth.UserAuthInformation{IsSystemAdmin: true})
	tenants := listTestTenants(t, tenantServer)
	if got := tenants[invitedTenantID].ClerkOrganizationID; got == nil {
		t.Errorf("Expected tenant %s to belong to organization %s, got none", invitedTenantID, created.ClerkOrganizationID)
	} else if *got != created.ClerkOrganizationID {
		t.Errorf("Expected tenant %s to belong to organization %s, got %q", invitedTenantID, created.ClerkOrganizationID, *got)
	}
	if got := tenants[otherTenantID].ClerkOrganizationID; got != nil {
		t.Errorf("Expected the tenant in X-Tenant-ID to have no organization, got %q", *got)
	}
}

func TestTenantRoutesRejectInvalidTenantIDs(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	// The invite routes check for a system admin before they read the tenant ID.
	tenantServer.setCaller(&auth.UserAuthInformation{IsSystemAdmin: true})
	inviteBody := `{"email": "first.user@example.com"}`

	// sendRequest names a valid tenant in X-Tenant-ID, so a 400 also shows that the routes don't fall
	// back to the header. The last ID is a UUID one hex digit short.
	for _, id := range []string{"not-a-uuid", "123", "6ba7b810-9dad-11d1-80b4-00c04fd430c"} {
		requests := []struct {
			method string
			path   string
			body   string
		}{
			{method: http.MethodPost, path: "/tenants/" + id + "/initial-invitation", body: inviteBody},
			{method: http.MethodDelete, path: "/tenants/" + id + "/initial-invitation"},
			{method: http.MethodPost, path: "/tenants/" + id + "/organization"},
		}
		for _, req := range requests {
			t.Run(req.method+" "+req.path, func(t *testing.T) {
				if status, body := sendRequest(t, tenantServer, req.method, req.path, req.body); status != http.StatusBadRequest {
					t.Errorf("Expected status %d, got %d: %s", http.StatusBadRequest, status, body)
				}
			})
		}
	}
}

func TestTenantRoutesReturnNotFoundForUnknownTenants(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	// Tenant IDs are random UUIDs, so no tenant has this one.
	unknownTenantID := uuid.New()

	checkNotFound := func(t *testing.T, status int, body []byte) {
		t.Helper()
		if status != http.StatusNotFound {
			t.Fatalf("Expected status %d, got %d: %s", http.StatusNotFound, status, body)
		}
		if got := codeFromErrorBody(t, body); got != "not_found" {
			t.Errorf("Expected error code %q, got %s", "not_found", body)
		}
	}

	t.Run("X-Tenant-ID", func(t *testing.T) {
		status, body := sendRequestWithTenantHeader(t, tenantServer, http.MethodGet, RouteCameras, "", unknownTenantID)
		checkNotFound(t, status, body)
	})

	// The invite routes check for a system admin before they read the tenant ID. sendRequest names an
	// existing tenant in X-Tenant-ID, so a 404 also shows that the routes don't fall back to the header.
	tenantServer.setCaller(&auth.UserAuthInformation{IsSystemAdmin: true})
	tenantPath := "/tenants/" + unknownTenantID.String()
	requests := []struct {
		method string
		path   string
		body   string
	}{
		{method: http.MethodPost, path: tenantPath + "/initial-invitation", body: `{"email": "first.user@example.com"}`},
		{method: http.MethodDelete, path: tenantPath + "/initial-invitation"},
		{method: http.MethodPost, path: tenantPath + "/organization"},
	}
	for _, req := range requests {
		t.Run(req.method+" "+req.path, func(t *testing.T) {
			status, body := sendRequest(t, tenantServer, req.method, req.path, req.body)
			checkNotFound(t, status, body)
		})
	}
}

func TestTenantRoutesRefuseMembersOfOtherTenants(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	groupingID := createTestGrouping(t, tenantServer, "Building 1")
	cameraID := createTestRaySharpCamera(t, tenantServer, "camera-1", []uint{groupingID})
	_, camerasBefore := listTestCameras(t, tenantServer)
	groupingsStatus, groupingsBefore := sendRequest(t, tenantServer, http.MethodGet, RouteCameraGroupings, "")
	if groupingsStatus != http.StatusOK {
		t.Fatalf("Expected status %d from GET %s, got %d: %s", http.StatusOK, RouteCameraGroupings, groupingsStatus, groupingsBefore)
	}

	// The outsider belongs to another tenant's organization rather than to one no tenant uses, so
	// the check must compare the caller's organizations with this tenant's, not just find a tenant
	// behind them.
	otherTenantID, otherClerkOrgID := createTenantWithOrg(t, tenantServer.tenantManagementService, "Other tenant")
	member := &auth.UserAuthInformation{ClerkOrganizationIDs: []string{tenantServer.clerkOrgID}}
	outsider := &auth.UserAuthInformation{ClerkOrganizationIDs: []string{otherClerkOrgID}}
	tenantServer.setCaller(outsider)

	// Without this, the 403s below could come from a caller who can't reach any tenant.
	if status, body := sendRequestWithTenantHeader(t, tenantServer, http.MethodGet, RouteCameras, "", otherTenantID); status != http.StatusOK {
		t.Fatalf("Expected status %d from GET %s for the outsider's own tenant, got %d: %s", http.StatusOK, RouteCameras, status, body)
	}

	cameraPath := fmt.Sprintf("/cameras/%d", cameraID)
	requests := []struct {
		method string
		path   string
		body   string
	}{
		{method: http.MethodGet, path: RouteCameras},
		{method: http.MethodPost, path: RouteCameras, body: addRaySharpCameraRequestBody(t, "camera-2", []uint{groupingID})},
		{method: http.MethodPatch, path: cameraPath, body: `{"record": {"port": 9090}}`},
		{method: http.MethodDelete, path: cameraPath},
		{method: http.MethodGet, path: RouteCamerasStatus},
		{method: http.MethodPost, path: cameraPath + "/activity-backfills", body: `{"start_date": "2025-01-01", "end_date": "2025-01-08", "detection_type": "Person"}`},
		{method: http.MethodGet, path: RouteCameraGroupings},
		{method: http.MethodPost, path: RouteCameraGroupings, body: `{"name": "Building 2"}`},
		{method: http.MethodPatch, path: fmt.Sprintf("/camera-groupings/%d", groupingID), body: `{"name": "Building 2"}`},
		{method: http.MethodGet, path: fmt.Sprintf("/camera-groupings/%d/daily-activity?start_date=2025-01-01&end_date=2025-01-08", groupingID)},
		{method: http.MethodDelete, path: fmt.Sprintf("/camera-groupings/%d", groupingID)},
	}
	for _, req := range requests {
		t.Run(req.method+" "+req.path, func(t *testing.T) {
			status, body := sendRequest(t, tenantServer, req.method, req.path, req.body)
			if status != http.StatusForbidden {
				t.Fatalf("Expected status %d, got %d: %s", http.StatusForbidden, status, body)
			}
			if got := codeFromErrorBody(t, body); got != "forbidden" {
				t.Errorf("Expected error code %q, got %s", "forbidden", body)
			}
		})
	}

	tenantServer.setCaller(member)
	if _, camerasAfter := listTestCameras(t, tenantServer); string(camerasAfter) != string(camerasBefore) {
		t.Errorf("Expected the refused requests to leave the cameras unchanged, got %s, want %s", camerasAfter, camerasBefore)
	}
	groupingsStatus, groupingsAfter := sendRequest(t, tenantServer, http.MethodGet, RouteCameraGroupings, "")
	if groupingsStatus != http.StatusOK {
		t.Fatalf("Expected status %d from GET %s, got %d: %s", http.StatusOK, RouteCameraGroupings, groupingsStatus, groupingsAfter)
	}
	if string(groupingsAfter) != string(groupingsBefore) {
		t.Errorf("Expected the refused requests to leave the camera groupings unchanged, got %s, want %s", groupingsAfter, groupingsBefore)
	}
}
