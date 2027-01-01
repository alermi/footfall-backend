package service

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"

	"github.com/alermi/footfall-backend/internal/cameraproxy"
	"github.com/alermi/footfall-backend/internal/camerastatus"
	"github.com/alermi/footfall-backend/internal/migrator"
	"github.com/alermi/footfall-backend/internal/models"
	"github.com/alermi/footfall-backend/internal/storage"
	"github.com/alermi/footfall-backend/internal/testutils"
)

var _ storage.TenantSecretsFactory = mockTenantSecretsFactory{}

type mockTenantSecretsFactory struct{}

func (mockTenantSecretsFactory) ForTenant(tenantID uuid.UUID) (storage.TenantSecrets, error) {
	return NewMockTenantSecretsStorage(), nil
}

// newTestTenantService migrates a fresh tenant schema for every call, so cameras one test inserts
// never show up in another.
func newTestTenantService(t *testing.T) *TenantService {
	t.Helper()
	ctx := t.Context()
	testStore := newTestStorage(t)

	tenantID := uuid.New()
	tenantSchemaName, _ := tenantSchemaNames(t, tenantID)
	createTestSchema(t, ctx, testStore, tenantSchemaName)
	t.Cleanup(func() { deleteSchema(t, testStore, tenantSchemaName) })
	if err := (&migrator.DBMigrator{}).MigrateTenantSchema(ctx, tenantID); err != nil {
		t.Fatalf("Failed to migrate the tenant schema: %v", err)
	}

	// Mirrors Bootstrap's wiring. Only Infisical is swapped out, for in-memory secrets,
	// because these tests don't cover how secrets are stored.
	tenantRepository := &storage.TenantRepository{}
	tenantSecretsFactory := mockTenantSecretsFactory{}
	cameraActivityServiceFactory := NewCameraActivityServiceFactory(testStore.tenantStore, tenantRepository, tenantSecretsFactory)
	tenantServiceFactory := NewTenantServiceFactory(tenantRepository, testStore.tenantStore, tenantSecretsFactory, nil, camerastatus.NewMap, cameraActivityServiceFactory)
	tenantService, err := tenantServiceFactory.ForTenant(tenantID)
	if err != nil {
		t.Fatalf("Failed to build the tenant service: %v", err)
	}
	return tenantService
}

func TestInitialization(t *testing.T) {
	tests := []struct {
		testName  string
		cameraIDs []uint
	}{
		{
			"single camera",
			[]uint{1},
		},
		{
			"no cameras",
			[]uint{},
		},
		{
			"multiple cameras",
			[]uint{1, 3, 5, 9},
		},
	}

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			tenantService := newTestTenantService(t)
			// Cameras exist as rows when the server starts. CreateRaySharpCamera would also put them in
			// the status map, which is Initialize's job here.
			testutils.InsertCameras(t, tenantService.tenantStore, tenantService.tenantID, tc.cameraIDs)

			initializeStartTimestamp := time.Now()
			if err := tenantService.Initialize(t.Context()); err != nil {
				t.Fatalf("Failed to initialize: %v", err)
			}
			initializeEndTimestamp := time.Now()

			statusMapEnties := tenantService.CamerasStatus()

			if len(statusMapEnties) != len(tc.cameraIDs) {
				t.Errorf("Status map does not contain the same amount of unique entries in the cameras slice")
			}

			for _, statusEntry := range statusMapEnties {
				if statusEntry.LastUpdated.Before(initializeStartTimestamp) || statusEntry.LastUpdated.After(initializeEndTimestamp) {
					t.Errorf("Unexpected last updated value: %v. Start timestamp: %v, End timestamp: %v", statusEntry.LastUpdated, initializeStartTimestamp, initializeEndTimestamp)
				}

				if statusEntry.State != camerastatus.StatusUnknown {
					t.Errorf("Unexpected camera status after initialization: %d", statusEntry.State)
				}
				if !slices.Contains(tc.cameraIDs, statusEntry.CameraID) {
					t.Errorf("Could not find status entry's camera id in cameras list")
				}
			}
		})
	}
}

var _ cameraActivityService = (*mockCameraActivityService)(nil)

type mockCameraActivityService struct {
	FetchMissingActivityFunc func(ctx context.Context, fetchRequest ActivityFetchParams, activityFetcher ActivityFetcher) (cameraproxy.FetchOutput, error)
	StoreFetchedActivityFunc func(ctx context.Context, activities []cameraproxy.ActivityFetchResult, dataFinalizer func(civil.Date) bool) error
}

func (m *mockCameraActivityService) FetchMissingActivity(ctx context.Context, fetchRequest ActivityFetchParams, activityFetcher ActivityFetcher) (cameraproxy.FetchOutput, error) {
	if m.FetchMissingActivityFunc != nil {
		return m.FetchMissingActivityFunc(ctx, fetchRequest, activityFetcher)
	}
	return cameraproxy.FetchOutput{}, nil
}

func (m *mockCameraActivityService) StoreFetchedActivity(ctx context.Context, activities []cameraproxy.ActivityFetchResult, dataFinalizer func(civil.Date) bool) error {
	if m.StoreFetchedActivityFunc != nil {
		return m.StoreFetchedActivityFunc(ctx, activities, dataFinalizer)
	}
	return nil
}

func TestFillMissingCameraCCActivity(t *testing.T) {
	tests := []struct {
		testName         string
		fetchRequest     ActivityFetchParams
		initCameraIDs    []uint
		fetchResults     []cameraproxy.ActivityFetchResult
		summaries        []cameraproxy.CameraSummary
		mockFetchError   error
		mockStoreError   error
		expectError      bool
		expectedStatuses map[uint]camerastatus.State
	}{
		{
			testName:         "Camera Disconnected",
			fetchRequest:     ActivityFetchParams{CameraFetchCriterias: []CameraFetchCriteria{{CameraID: 1}}},
			initCameraIDs:    []uint{1},
			fetchResults:     []cameraproxy.ActivityFetchResult{},
			summaries:        []cameraproxy.CameraSummary{{CameraID: 1, ConnectionError: "timeout"}},
			expectedStatuses: map[uint]camerastatus.State{1: camerastatus.StatusDisconnected},
		},
		{
			testName:         "Camera Fetch Error",
			fetchRequest:     ActivityFetchParams{CameraFetchCriterias: []CameraFetchCriteria{{CameraID: 2}}},
			initCameraIDs:    []uint{2},
			fetchResults:     []cameraproxy.ActivityFetchResult{},
			summaries:        []cameraproxy.CameraSummary{{CameraID: 2, FetchErrors: []string{"bad data"}, SuccessfulFetches: 0}},
			expectedStatuses: map[uint]camerastatus.State{2: camerastatus.StatusFetchError},
		},
		{
			testName:         "Camera Success",
			fetchRequest:     ActivityFetchParams{CameraFetchCriterias: []CameraFetchCriteria{{CameraID: 3}}},
			initCameraIDs:    []uint{3},
			fetchResults:     []cameraproxy.ActivityFetchResult{},
			summaries:        []cameraproxy.CameraSummary{{CameraID: 3, SuccessfulFetches: 1}},
			expectedStatuses: map[uint]camerastatus.State{3: camerastatus.StatusConnected},
		},
		{
			testName:         "Partial Success",
			fetchRequest:     ActivityFetchParams{CameraFetchCriterias: []CameraFetchCriteria{{CameraID: 4}}},
			initCameraIDs:    []uint{4},
			fetchResults:     []cameraproxy.ActivityFetchResult{},
			summaries:        []cameraproxy.CameraSummary{{CameraID: 4, FetchErrors: []string{"timeout on day 1"}, SuccessfulFetches: 2}},
			expectedStatuses: map[uint]camerastatus.State{4: camerastatus.StatusConnected},
		},
		{
			testName:         "No Activity To Fetch",
			fetchRequest:     ActivityFetchParams{CameraFetchCriterias: []CameraFetchCriteria{{CameraID: 5}}},
			initCameraIDs:    []uint{5},
			fetchResults:     []cameraproxy.ActivityFetchResult{},
			summaries:        []cameraproxy.CameraSummary{{CameraID: 5, FetchErrors: []string{}, SuccessfulFetches: 0}},
			expectedStatuses: map[uint]camerastatus.State{5: camerastatus.StatusConnected},
		},
		{
			testName:         "Empty Fetch Request",
			fetchRequest:     ActivityFetchParams{CameraFetchCriterias: []CameraFetchCriteria{}},
			initCameraIDs:    []uint{6},
			fetchResults:     []cameraproxy.ActivityFetchResult{},
			summaries:        []cameraproxy.CameraSummary{},
			expectedStatuses: map[uint]camerastatus.State{6: camerastatus.StatusUnknown},
		},
		{
			testName:      "Multiple Cameras Mixed States",
			fetchRequest:  ActivityFetchParams{CameraFetchCriterias: []CameraFetchCriteria{{CameraID: 7}, {CameraID: 8}, {CameraID: 9}}},
			initCameraIDs: []uint{7, 8, 9},
			fetchResults:  []cameraproxy.ActivityFetchResult{},
			summaries: []cameraproxy.CameraSummary{
				{CameraID: 7, SuccessfulFetches: 1},
				{CameraID: 8, ConnectionError: "dial error"},
				{CameraID: 9, FetchErrors: []string{"bad response"}, SuccessfulFetches: 0},
			},
			expectedStatuses: map[uint]camerastatus.State{
				7: camerastatus.StatusConnected,
				8: camerastatus.StatusDisconnected,
				9: camerastatus.StatusFetchError,
			},
		},
		{
			// A camera removed while its fetch ran has no entry, and its summary must not add one.
			testName:         "Summary For Camera Without Entry",
			fetchRequest:     ActivityFetchParams{CameraFetchCriterias: []CameraFetchCriteria{{CameraID: 99}}},
			initCameraIDs:    []uint{1},
			fetchResults:     []cameraproxy.ActivityFetchResult{},
			summaries:        []cameraproxy.CameraSummary{{CameraID: 99, SuccessfulFetches: 1}},
			expectedStatuses: map[uint]camerastatus.State{1: camerastatus.StatusUnknown},
		},
		{
			testName:         "Fetch Orchestration Error",
			fetchRequest:     ActivityFetchParams{CameraFetchCriterias: []CameraFetchCriteria{{CameraID: 1}}},
			initCameraIDs:    []uint{1},
			mockFetchError:   errors.New("proxy down"),
			expectError:      true,
			expectedStatuses: map[uint]camerastatus.State{1: camerastatus.StatusUnknown},
		},
		{
			testName:         "Store Fetched Activity Error",
			fetchRequest:     ActivityFetchParams{CameraFetchCriterias: []CameraFetchCriteria{{CameraID: 2}}},
			initCameraIDs:    []uint{2},
			summaries:        []cameraproxy.CameraSummary{{CameraID: 2, SuccessfulFetches: 1}},
			mockStoreError:   errors.New("db full"),
			expectError:      true,
			expectedStatuses: map[uint]camerastatus.State{2: camerastatus.StatusConnected},
		},
	}

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			fetchOutput := cameraproxy.FetchOutput{ActivityFetchResults: tc.fetchResults, CameraSummaries: tc.summaries}

			mockCameraActivityService := mockCameraActivityService{
				FetchMissingActivityFunc: func(ctx context.Context, fetchRequest ActivityFetchParams, activityFetcher ActivityFetcher) (cameraproxy.FetchOutput, error) {
					if tc.mockFetchError != nil {
						return cameraproxy.FetchOutput{}, tc.mockFetchError
					}
					return fetchOutput, nil
				},
				StoreFetchedActivityFunc: func(ctx context.Context, activities []cameraproxy.ActivityFetchResult, dataFinalizer func(civil.Date) bool) error {
					if tc.mockStoreError != nil {
						return tc.mockStoreError
					}
					if !reflect.DeepEqual(activities, tc.fetchResults) {
						t.Errorf("StoreFetchedActivity called with the wrong data.\nExpected: %v\nGot: %v", tc.fetchResults, activities)
					}
					return nil
				},
			}

			// Seeding the status map directly keeps this test free of Postgres. TestInitialization
			// covers how Initialize fills it.
			cameraStatusMap := camerastatus.NewMap()
			for _, cameraID := range tc.initCameraIDs {
				cameraStatusMap.Set(cameraID, camerastatus.StatusUnknown)
			}
			tenantService := TenantService{
				cameraStatusMap:       cameraStatusMap,
				cameraActivityService: &mockCameraActivityService,
			}

			_, err := tenantService.FillMissingCameraCCActivity(t.Context(), tc.fetchRequest)
			if (err != nil) != tc.expectError {
				t.Fatalf("Expected error: %v, got error: %v", tc.expectError, err)
			}

			cameraStatuses := tenantService.CamerasStatus()
			if len(cameraStatuses) != len(tc.expectedStatuses) {
				t.Errorf("Expected %d camera statuses, but got %d", len(tc.expectedStatuses), len(cameraStatuses))
			}

			for _, status := range cameraStatuses {
				expectedState, exists := tc.expectedStatuses[status.CameraID]

				if !exists {
					t.Errorf("Camera %d was in the output, but not expected", status.CameraID)
					continue
				}

				if status.State != expectedState {
					t.Errorf("Camera %d: expected status %v, but got %v", status.CameraID, expectedState, status.State)
				}
			}
		})
	}
}

func TestRemoveCameraDuringFetch(t *testing.T) {
	tenantService := newTestTenantService(t)
	ctx := t.Context()

	credentials := models.CameraCredentials{Username: "test-user", Password: "test-password"}
	details := models.RaySharpDetails{P2PID: "test-p2p", Port: 8080, P2PType: "tutk", OEMType: "default", Protocol: "https"}
	camera, err := tenantService.CreateRaySharpCamera(ctx, credentials, details, nil)
	if err != nil {
		t.Fatalf("Failed to create the camera: %v", err)
	}

	// The camera is removed inside the fetch, the window a scheduler run leaves open when a
	// client deletes the camera while the camera calls are still running.
	tenantService.cameraActivityService = &mockCameraActivityService{
		FetchMissingActivityFunc: func(ctx context.Context, fetchRequest ActivityFetchParams, activityFetcher ActivityFetcher) (cameraproxy.FetchOutput, error) {
			if err := tenantService.RemoveCamera(ctx, camera.ID); err != nil {
				return cameraproxy.FetchOutput{}, err
			}
			return cameraproxy.FetchOutput{CameraSummaries: []cameraproxy.CameraSummary{{CameraID: camera.ID, SuccessfulFetches: 1}}}, nil
		},
	}

	fetchRequest := ActivityFetchParams{CameraFetchCriterias: []CameraFetchCriteria{{CameraID: camera.ID}}}
	if _, err := tenantService.FillMissingCameraCCActivity(ctx, fetchRequest); err != nil {
		t.Fatalf("Failed to fill missing activity: %v", err)
	}

	if status, ok := tenantService.CamerasStatus()[camera.ID]; ok {
		t.Errorf("Expected removed camera %d to have no status, got %v", camera.ID, status.State)
	}
}

// cameraGroupingIDs sorts the IDs because the order of a camera's groupings isn't part of the
// contract.
func cameraGroupingIDs(camera models.Camera) []uint {
	groupingIDs := make([]uint, 0, len(camera.CameraGroupings))
	for _, grouping := range camera.CameraGroupings {
		groupingIDs = append(groupingIDs, grouping.ID)
	}
	slices.Sort(groupingIDs)
	return groupingIDs
}

func groupingIDsByCamera(cameras []models.Camera) map[uint][]uint {
	groupingIDs := make(map[uint][]uint, len(cameras))
	for _, camera := range cameras {
		groupingIDs[camera.ID] = cameraGroupingIDs(camera)
	}
	return groupingIDs
}

func TestCreateCameraWithGroupings(t *testing.T) {
	tests := []struct {
		testName        string
		groupingIDs     []uint
		wantErr         error
		wantGroupingIDs []uint
	}{
		{testName: "nil grouping IDs", groupingIDs: nil},
		{testName: "empty grouping IDs", groupingIDs: []uint{}},
		{testName: "two groupings", groupingIDs: []uint{1, 2}, wantGroupingIDs: []uint{1, 2}},
		{testName: "repeated grouping", groupingIDs: []uint{1, 1}, wantGroupingIDs: []uint{1}},
		{testName: "repeated grouping among others", groupingIDs: []uint{2, 1, 2}, wantGroupingIDs: []uint{1, 2}},
		{testName: "unknown grouping", groupingIDs: []uint{99}, wantErr: storage.ErrCameraGroupingNotFound},
		{testName: "unknown grouping after a valid one", groupingIDs: []uint{1, 99}, wantErr: storage.ErrCameraGroupingNotFound},
		{testName: "zero grouping ID", groupingIDs: []uint{0}, wantErr: storage.ErrCameraGroupingNotFound},
		{testName: "zero grouping ID after a valid one", groupingIDs: []uint{1, 0}, wantErr: storage.ErrCameraGroupingNotFound},
	}

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			tenantService := newTestTenantService(t)
			store, tenantID := tenantService.tenantStore, tenantService.tenantID
			testutils.InsertGroupings(t, store, tenantID, map[uint]string{1: "Building 1", 2: "Building 2"})

			credentials := models.CameraCredentials{Username: "test-user", Password: "test-password"}
			details := models.RaySharpDetails{P2PID: "test-p2p", Port: 8080, P2PType: "tutk", OEMType: "default", Protocol: "https"}
			camera, err := tenantService.CreateRaySharpCamera(t.Context(), credentials, details, tc.groupingIDs)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Expected error %v, got: %v", tc.wantErr, err)
			}

			cameras, err := tenantService.CamerasIncludingGroupings(t.Context())
			if err != nil {
				t.Fatalf("Failed to get the cameras: %v", err)
			}
			if tc.wantErr != nil {
				if len(cameras) != 0 {
					t.Errorf("Expected no camera after a failed create, found %d", len(cameras))
				}
				return
			}
			if camera == nil {
				t.Fatal("Expected the created camera, got nil")
			}
			if got := cameraGroupingIDs(*camera); !slices.Equal(got, tc.wantGroupingIDs) {
				t.Errorf("Expected the created camera to be in groupings %v, got %v", tc.wantGroupingIDs, got)
			}
			if len(cameras) != 1 || cameras[0].ID != camera.ID {
				t.Fatalf("Expected the tenant to list only camera %d, got %d cameras", camera.ID, len(cameras))
			}
			if got := cameraGroupingIDs(cameras[0]); !slices.Equal(got, tc.wantGroupingIDs) {
				t.Errorf("Expected the listed camera to be in groupings %v, got %v", tc.wantGroupingIDs, got)
			}
		})
	}
}

var errCredentialsUpdate = errors.New("credentials update failed")

// failingCredentialsUpdate stands in for Infisical being down when a camera's credentials change.
type failingCredentialsUpdate struct {
	storage.TenantSecrets
	beforeFailing func()
}

func (f failingCredentialsUpdate) UpdateCameraCredentials(p2pID string, credentials models.CameraCredentials) error {
	if f.beforeFailing != nil {
		f.beforeFailing()
	}
	return errCredentialsUpdate
}

func TestFailedModifyCameraChangesNothing(t *testing.T) {
	tests := []struct {
		testName               string
		groupingIDs            []uint
		credentialsUpdateFails bool
		wantErr                error
	}{
		{testName: "unknown grouping", groupingIDs: []uint{2, 99}, wantErr: storage.ErrCameraGroupingNotFound},
		{testName: "failed credentials update", groupingIDs: []uint{2, 3}, credentialsUpdateFails: true, wantErr: errCredentialsUpdate},
	}

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			ctx := t.Context()
			tenantService := newTestTenantService(t)
			store, tenantID := tenantService.tenantStore, tenantService.tenantID
			testutils.InsertGroupings(t, store, tenantID, map[uint]string{1: "Building 1", 2: "Building 2", 3: "Building 3"})

			credentials := models.CameraCredentials{Username: "test-user", Password: "test-password"}
			details := models.RaySharpDetails{P2PID: "test-p2p", Port: 8080, DDNSIDServerAddr: "ddns.example.com", P2PType: "tutk", OEMType: "default", Protocol: "https"}
			camera, err := tenantService.CreateRaySharpCamera(ctx, credentials, details, []uint{1, 2})
			if err != nil {
				t.Fatalf("Failed to create the camera: %v", err)
			}
			if tc.credentialsUpdateFails {
				tenantService.tenantSecrets = failingCredentialsUpdate{TenantSecrets: tenantService.tenantSecrets}
			}

			port, ddnsIDServerAddr, p2pType, oemType, protocol := 9090, "", "new-p2p-type", "new-oem-type", "http"
			err = tenantService.ModifyCamera(ctx, camera.ID, ModifyCameraRequest{
				Record: &storage.ModifyCameraRepositoryRequest{
					Port:             &port,
					DDNSIDServerAddr: &ddnsIDServerAddr,
					P2PType:          &p2pType,
					OEMType:          &oemType,
					Protocol:         &protocol,
				},
				Credentials: &models.CameraCredentials{Username: "new-user", Password: "new-password"},
				GroupingIDs: &tc.groupingIDs,
			})
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Expected error %v, got: %v", tc.wantErr, err)
			}

			cameras, err := tenantService.CamerasIncludingGroupings(ctx)
			if err != nil {
				t.Fatalf("Failed to get the cameras: %v", err)
			}
			if len(cameras) != 1 {
				t.Fatalf("Expected 1 camera, got %d", len(cameras))
			}
			if got := cameras[0].RaySharp; got == nil || *got != details {
				t.Errorf("Expected the settings to stay %+v, got %+v", details, got)
			}
			if got, want := cameraGroupingIDs(cameras[0]), []uint{1, 2}; !slices.Equal(got, want) {
				t.Errorf("Expected the camera to stay in groupings %v, got %v", want, got)
			}
			gotCredentials, err := tenantService.tenantSecrets.CameraCredentials(details.P2PID)
			if err != nil {
				t.Fatalf("Failed to get the credentials: %v", err)
			}
			if gotCredentials != credentials {
				t.Errorf("Expected the credentials to stay %+v, got %+v", credentials, gotCredentials)
			}
		})
	}
}

func TestFailedModifyCameraKeepsLaterChanges(t *testing.T) {
	failedPort, laterPort := 9090, 7070
	newCredentials := &models.CameraCredentials{Username: "new-user", Password: "new-password"}
	tests := []struct {
		testName        string
		failedRequest   ModifyCameraRequest
		laterRequest    ModifyCameraRequest
		wantPort        int
		wantGroupingIDs []uint
	}{
		{
			testName:        "settings",
			failedRequest:   ModifyCameraRequest{Record: &storage.ModifyCameraRepositoryRequest{Port: &failedPort}, Credentials: newCredentials},
			laterRequest:    ModifyCameraRequest{Record: &storage.ModifyCameraRepositoryRequest{Port: &laterPort}},
			wantPort:        laterPort,
			wantGroupingIDs: []uint{1},
		},
		{
			testName:        "groupings",
			failedRequest:   ModifyCameraRequest{GroupingIDs: &[]uint{2}, Credentials: newCredentials},
			laterRequest:    ModifyCameraRequest{GroupingIDs: &[]uint{3}},
			wantPort:        8080,
			wantGroupingIDs: []uint{3},
		},
	}

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			ctx := t.Context()
			tenantService := newTestTenantService(t)
			store, tenantID := tenantService.tenantStore, tenantService.tenantID
			testutils.InsertGroupings(t, store, tenantID, map[uint]string{1: "Building 1", 2: "Building 2", 3: "Building 3"})

			credentials := models.CameraCredentials{Username: "test-user", Password: "test-password"}
			details := models.RaySharpDetails{P2PID: "test-p2p", Port: 8080, P2PType: "tutk", OEMType: "default", Protocol: "https"}
			camera, err := tenantService.CreateRaySharpCamera(ctx, credentials, details, []uint{1})
			if err != nil {
				t.Fatalf("Failed to create the camera: %v", err)
			}

			// The later request runs inside the credentials update, the window between the failed
			// request's own changes and their rollback.
			tenantService.tenantSecrets = failingCredentialsUpdate{
				TenantSecrets: tenantService.tenantSecrets,
				beforeFailing: func() {
					if err := tenantService.ModifyCamera(ctx, camera.ID, tc.laterRequest); err != nil {
						t.Errorf("Failed to modify the camera before the rollback: %v", err)
					}
				},
			}

			err = tenantService.ModifyCamera(ctx, camera.ID, tc.failedRequest)
			if !errors.Is(err, errCredentialsUpdate) {
				t.Fatalf("Expected error %v, got: %v", errCredentialsUpdate, err)
			}

			cameras, err := tenantService.CamerasIncludingGroupings(ctx)
			if err != nil {
				t.Fatalf("Failed to get the cameras: %v", err)
			}
			if len(cameras) != 1 {
				t.Fatalf("Expected 1 camera, got %d", len(cameras))
			}
			if got := cameras[0].RaySharp.Port; got != tc.wantPort {
				t.Errorf("Expected port %d, got %d", tc.wantPort, got)
			}
			if got := cameraGroupingIDs(cameras[0]); !slices.Equal(got, tc.wantGroupingIDs) {
				t.Errorf("Expected groupings %v, got %v", tc.wantGroupingIDs, got)
			}
		})
	}
}

func TestConcurrentGroupingChangesDontMix(t *testing.T) {
	ctx := t.Context()
	tenantService := newTestTenantService(t)
	store, tenantID := tenantService.tenantStore, tenantService.tenantID
	testutils.InsertCameras(t, store, tenantID, []uint{1})
	testutils.InsertGroupings(t, store, tenantID, map[uint]string{1: "Building 1", 2: "Building 2", 3: "Building 3"})

	// Each request moves the camera to a single grouping. Several want the same one, because those
	// can clash too.
	var wg sync.WaitGroup
	for i := range uint(12) {
		groupingIDs := []uint{i%3 + 1}
		wg.Go(func() {
			if err := tenantService.ModifyCamera(ctx, 1, ModifyCameraRequest{GroupingIDs: &groupingIDs}); err != nil {
				t.Errorf("Failed to change the groupings to %v: %v", groupingIDs, err)
			}
		})
	}
	wg.Wait()

	cameras, err := tenantService.CamerasIncludingGroupings(ctx)
	if err != nil {
		t.Fatalf("Failed to get the cameras: %v", err)
	}
	if got := groupingIDsByCamera(cameras)[1]; len(got) != 1 {
		t.Errorf("Expected the camera to be in only one request's grouping, got %v", got)
	}
}

func TestModifyCameraGroupings(t *testing.T) {
	tests := []struct {
		testName   string
		cameraID   uint
		groupingID uint
		wantErr    error
	}{
		{testName: "active camera and grouping", cameraID: 1, groupingID: 1},
		{testName: "unknown camera", cameraID: 99, groupingID: 1, wantErr: storage.ErrCameraNotFound},
		{testName: "soft-deleted camera", cameraID: 2, groupingID: 1, wantErr: storage.ErrCameraNotFound},
		{testName: "unknown grouping", cameraID: 1, groupingID: 99, wantErr: storage.ErrCameraGroupingNotFound},
	}

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			tenantService := newTestTenantService(t)
			store, tenantID := tenantService.tenantStore, tenantService.tenantID
			testutils.InsertCameras(t, store, tenantID, []uint{1, 2})
			testutils.InsertGroupings(t, store, tenantID, map[uint]string{1: "Building 1"})
			testutils.SoftDeleteCameras(t, store, tenantID, []uint{2})

			groupingIDs := []uint{tc.groupingID}
			err := tenantService.ModifyCamera(t.Context(), tc.cameraID, ModifyCameraRequest{GroupingIDs: &groupingIDs})
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Expected error %v, got: %v", tc.wantErr, err)
			}
			if tc.wantErr != nil {
				return
			}

			cameras, err := tenantService.CamerasIncludingGroupings(t.Context())
			if err != nil {
				t.Fatalf("Failed to get the cameras: %v", err)
			}
			if got := groupingIDsByCamera(cameras)[tc.cameraID]; !slices.Equal(got, []uint{tc.groupingID}) {
				t.Errorf("Expected camera %d to be in grouping %d, got groupings %v", tc.cameraID, tc.groupingID, got)
			}
		})
	}
}

func TestCamerasIncludingGroupings(t *testing.T) {
	tests := []struct {
		testName         string
		cameraIDs        []uint
		groupings        map[uint]string
		links            map[uint][]uint
		deletedCameraIDs []uint
		want             map[uint][]uint
	}{
		{
			testName: "no cameras",
			want:     map[uint][]uint{},
		},
		{
			testName:  "cameras without groupings",
			cameraIDs: []uint{1, 2},
			want:      map[uint][]uint{1: {}, 2: {}},
		},
		{
			testName:  "cameras with and without groupings",
			cameraIDs: []uint{1, 2, 3},
			groupings: map[uint]string{1: "Building 1", 2: "Building 2"},
			links:     map[uint][]uint{1: {1, 2}, 3: {2}},
			want:      map[uint][]uint{1: {1, 2}, 2: {}, 3: {2}},
		},
		{
			testName:         "soft-deleted camera",
			cameraIDs:        []uint{1, 2},
			groupings:        map[uint]string{1: "Building 1"},
			links:            map[uint][]uint{1: {1}, 2: {1}},
			deletedCameraIDs: []uint{2},
			want:             map[uint][]uint{1: {1}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			tenantService := newTestTenantService(t)
			store, tenantID := tenantService.tenantStore, tenantService.tenantID
			testutils.InsertCameras(t, store, tenantID, tc.cameraIDs)
			testutils.InsertGroupings(t, store, tenantID, tc.groupings)
			testutils.LinkCameras(t, store, tenantID, tc.links)
			testutils.SoftDeleteCameras(t, store, tenantID, tc.deletedCameraIDs)

			cameras, err := tenantService.CamerasIncludingGroupings(t.Context())
			if err != nil {
				t.Fatalf("Failed to get the cameras: %v", err)
			}
			// The length check catches a camera listed twice, which the map would hide.
			if got := groupingIDsByCamera(cameras); len(cameras) != len(tc.want) || !maps.EqualFunc(got, tc.want, slices.Equal) {
				t.Errorf("Expected cameras with groupings %v, got %d cameras: %v", tc.want, len(cameras), got)
			}
		})
	}
}
