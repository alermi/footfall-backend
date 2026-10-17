package service

import (
	"context"
	"errors"
	"fmt"
	"go-listen/internal/cameraproxy"
	"go-listen/internal/camerastatus"
	"go-listen/internal/migrator"
	"go-listen/internal/models"
	"go-listen/internal/storage"
	"reflect"
	"slices"
	"testing"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"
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

	// Mirrors BootstrapServiceLayer's wiring. Only Infisical is swapped out, for in-memory secrets,
	// because these tests never read a secret.
	tenantRepository := &storage.TenantRepository{}
	tenantSecretsFactory := mockTenantSecretsFactory{}
	cameraActivityServiceFactory := NewCameraActivityServiceFactory(testStore.tenantStore, tenantRepository, tenantSecretsFactory)
	tenantServiceFactory := NewTenantServiceFactory(tenantRepository, testStore.tenantStore, tenantSecretsFactory, nil, camerastatus.NewCameraStatusMap, cameraActivityServiceFactory)
	tenantService, err := tenantServiceFactory.ForTenant(tenantID)
	if err != nil {
		t.Fatalf("Failed to build the tenant service: %v", err)
	}
	return tenantService
}

// insertTestCameras adds cameras the way they exist when the server starts: as rows in the
// database. CreateCamera would also put them in the status map, which is Initialize's job here.
func insertTestCameras(t *testing.T, tenantService *TenantService, cameraIDs []uint) {
	t.Helper()
	if err := tenantService.tenantStore.WithTenantTx(t.Context(), tenantService.tenantID, func(tx storage.TenantTx) error {
		for _, cameraID := range cameraIDs {
			camera := models.Camera{
				ID: cameraID,
				// Camera.BeforeCreate rejects an empty p2p_id, and the column is unique.
				CameraConnectionConfig: models.CameraConnectionConfig{P2pId: fmt.Sprintf("test-p2p-%d", cameraID)},
			}
			if err := tenantService.tenantRepository.InsertCamera(tx, &camera); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("Failed to insert the test cameras: %v", err)
	}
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
			insertTestCameras(t, tenantService, tc.cameraIDs)

			initializeStartTimestamp := time.Now()
			if err := tenantService.Initialize(t.Context()); err != nil {
				t.Fatalf("Failed to initialize: %v", err)
			}
			initializeEndTimestamp := time.Now()

			statusMapEnties := tenantService.GetAllCamerasStatus()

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
			testName:      "Fetch For Uninitialized Camera",
			fetchRequest:  ActivityFetchParams{CameraFetchCriterias: []CameraFetchCriteria{{CameraID: 99}}},
			initCameraIDs: []uint{1},
			fetchResults:  []cameraproxy.ActivityFetchResult{},
			summaries:     []cameraproxy.CameraSummary{{CameraID: 99, SuccessfulFetches: 1}},
			expectedStatuses: map[uint]camerastatus.State{
				1:  camerastatus.StatusUnknown,
				99: camerastatus.StatusConnected,
			},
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
			cameraStatusMap := camerastatus.NewCameraStatusMap()
			for _, cameraID := range tc.initCameraIDs {
				cameraStatusMap.Set(cameraID, camerastatus.StatusUnknown)
			}
			tenantService := TenantService{
				cameraStatusMap:       cameraStatusMap,
				cameraActivityService: &mockCameraActivityService,
			}

			err := tenantService.FillMissingCameraCCActivity(t.Context(), tc.fetchRequest)
			if (err != nil) != tc.expectError {
				t.Fatalf("Expected error: %v, got error: %v", tc.expectError, err)
			}

			cameraStatuses := tenantService.GetAllCamerasStatus()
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

// insertTestGroupings gives the groupings fixed IDs, the way insertTestCameras does for cameras, so a
// test table can name them.
func insertTestGroupings(t *testing.T, tenantService *TenantService, groupingIDs []uint) {
	t.Helper()
	if err := tenantService.tenantStore.WithTenantTx(t.Context(), tenantService.tenantID, func(tx storage.TenantTx) error {
		for _, groupingID := range groupingIDs {
			grouping := models.CameraGrouping{ID: groupingID, Name: fmt.Sprintf("test-grouping-%d", groupingID)}
			if err := tenantService.tenantRepository.InsertCameraGrouping(tx, &grouping); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("Failed to insert the test groupings: %v", err)
	}
}

func linkTestCameras(t *testing.T, tenantService *TenantService, groupingIDsByCameraID map[uint][]uint) {
	t.Helper()
	if err := tenantService.tenantStore.WithTenantTx(t.Context(), tenantService.tenantID, func(tx storage.TenantTx) error {
		for cameraID, groupingIDs := range groupingIDsByCameraID {
			for _, groupingID := range groupingIDs {
				if err := tenantService.tenantRepository.AddCameraToGrouping(tx, cameraID, groupingID); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("Failed to link the test cameras to their groupings: %v", err)
	}
}

func softDeleteTestCameras(t *testing.T, tenantService *TenantService, cameraIDs []uint) {
	t.Helper()
	if err := tenantService.tenantStore.WithTenantTx(t.Context(), tenantService.tenantID, func(tx storage.TenantTx) error {
		for _, cameraID := range cameraIDs {
			if err := tenantService.tenantRepository.DeleteCamera(tx, cameraID); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("Failed to soft-delete the test cameras: %v", err)
	}
}

func softDeleteTestGroupings(t *testing.T, tenantService *TenantService, groupingIDs []uint) {
	t.Helper()
	if err := tenantService.tenantStore.WithTenantTx(t.Context(), tenantService.tenantID, func(tx storage.TenantTx) error {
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

// readCamerasAndLinks includes soft-deleted cameras. CreateCamera's compensating rollback only
// soft-deletes, and a failed CreateCamera has to leave no camera row at all.
func readCamerasAndLinks(t *testing.T, tenantService *TenantService) ([]models.Camera, []models.CameraCameraGrouping) {
	t.Helper()
	var cameras []models.Camera
	var links []models.CameraCameraGrouping
	if err := tenantService.tenantStore.WithTenantTx(t.Context(), tenantService.tenantID, func(tx storage.TenantTx) error {
		if err := tx.Gorm().Unscoped().Order("id").Find(&cameras).Error; err != nil {
			return err
		}
		return tx.Gorm().Order(models.ColCameraCameraGroupingCameraId + ", " + models.ColCameraCameraGroupingCameraGroupingId).Find(&links).Error
	}); err != nil {
		t.Fatalf("Failed to read the cameras and their grouping links: %v", err)
	}
	return cameras, links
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
		{testName: "repeated grouping, not adjacent", groupingIDs: []uint{2, 1, 2}, wantGroupingIDs: []uint{1, 2}},
		// Grouping IDs are linked in ascending order. In the "after a valid one" cases the invalid ID is
		// the higher one, so the valid link is written first and has to be rolled back. 0 sorts first,
		// so its case fails before any link is written.
		{testName: "unknown grouping", groupingIDs: []uint{99}, wantErr: storage.ErrCameraGroupingNotFound},
		{testName: "unknown grouping after a valid one", groupingIDs: []uint{1, 99}, wantErr: storage.ErrCameraGroupingNotFound},
		{testName: "zero grouping ID", groupingIDs: []uint{0}, wantErr: storage.ErrCameraGroupingNotFound},
		{testName: "zero grouping ID after a valid one", groupingIDs: []uint{1, 0}, wantErr: storage.ErrCameraGroupingNotFound},
		{testName: "soft-deleted grouping", groupingIDs: []uint{3}, wantErr: storage.ErrCameraGroupingNotFound},
		{testName: "soft-deleted grouping after a valid one", groupingIDs: []uint{1, 3}, wantErr: storage.ErrCameraGroupingNotFound},
	}

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			tenantService := newTestTenantService(t)
			insertTestGroupings(t, tenantService, []uint{1, 2, 3})
			softDeleteTestGroupings(t, tenantService, []uint{3})

			credentials := models.CameraCredentials{Username: "test-user", Password: "test-password"}
			err := tenantService.CreateCamera(t.Context(), credentials, models.CameraConnectionConfig{P2pId: "test-p2p"}, tc.groupingIDs)
			cameras, links := readCamerasAndLinks(t, tenantService)

			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("Expected error %v, got: %v", tc.wantErr, err)
				}
				if len(cameras) != 0 {
					t.Errorf("Expected the camera insert to be rolled back, found %d camera rows", len(cameras))
				}
				if len(links) != 0 {
					t.Errorf("Expected no grouping links, found %v", links)
				}
				return
			}

			if err != nil {
				t.Fatalf("Failed to create the camera: %v", err)
			}
			if len(cameras) != 1 {
				t.Fatalf("Expected one camera row, found %d", len(cameras))
			}
			camera := cameras[0]
			if camera.DeletedAt.Valid {
				t.Errorf("Expected the camera to be active, but it is soft-deleted")
			}
			if camera.CameraGroupingId != nil {
				t.Errorf("Expected the legacy camera_grouping_id to stay NULL, got %d", *camera.CameraGroupingId)
			}
			wantLinks := []models.CameraCameraGrouping{}
			for _, groupingID := range tc.wantGroupingIDs {
				wantLinks = append(wantLinks, models.CameraCameraGrouping{CameraID: camera.ID, CameraGroupingID: groupingID})
			}
			if !slices.Equal(links, wantLinks) {
				t.Errorf("Expected grouping links %v, got %v", wantLinks, links)
			}
		})
	}
}

func TestAddCameraToGrouping(t *testing.T) {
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
		{testName: "soft-deleted grouping", cameraID: 1, groupingID: 2, wantErr: storage.ErrCameraGroupingNotFound},
	}

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			tenantService := newTestTenantService(t)
			insertTestCameras(t, tenantService, []uint{1, 2})
			insertTestGroupings(t, tenantService, []uint{1, 2})
			softDeleteTestCameras(t, tenantService, []uint{2})
			softDeleteTestGroupings(t, tenantService, []uint{2})

			// Commits even when the call fails, so the link check below can't pass just because a
			// rollback removed a row the call shouldn't have written.
			var err error
			if txErr := tenantService.tenantStore.WithTenantTx(t.Context(), tenantService.tenantID, func(tx storage.TenantTx) error {
				err = tenantService.tenantRepository.AddCameraToGrouping(tx, tc.cameraID, tc.groupingID)
				return nil
			}); txErr != nil {
				t.Fatalf("Failed to commit the transaction: %v", txErr)
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Expected error %v, got: %v", tc.wantErr, err)
			}

			_, links := readCamerasAndLinks(t, tenantService)
			wantLinks := []models.CameraCameraGrouping{}
			if tc.wantErr == nil {
				wantLinks = append(wantLinks, models.CameraCameraGrouping{CameraID: tc.cameraID, CameraGroupingID: tc.groupingID})
			}
			if !slices.Equal(links, wantLinks) {
				t.Errorf("Expected grouping links %v, got %v", wantLinks, links)
			}
		})
	}
}

func TestGetAllCamerasIncludingGroupings(t *testing.T) {
	tests := []struct {
		testName           string
		cameraIDs          []uint
		groupingIDs        []uint
		links              map[uint][]uint
		deletedCameraIDs   []uint
		deletedGroupingIDs []uint
		wantCameraIDs      []uint
		wantGroupingIDs    map[uint][]uint
	}{
		{
			testName: "no cameras",
		},
		{
			testName:      "cameras without groupings",
			cameraIDs:     []uint{2, 1},
			wantCameraIDs: []uint{1, 2},
		},
		{
			testName: "cameras with and without groupings",
			// Inserted out of id order, so the result's order has to come from the query.
			cameraIDs:       []uint{3, 1, 2},
			groupingIDs:     []uint{1, 2},
			links:           map[uint][]uint{1: {1, 2}, 3: {2}},
			wantCameraIDs:   []uint{1, 2, 3},
			wantGroupingIDs: map[uint][]uint{1: {1, 2}, 3: {2}},
		},
		{
			testName:         "soft-deleted camera",
			cameraIDs:        []uint{1, 2},
			groupingIDs:      []uint{1},
			links:            map[uint][]uint{1: {1}, 2: {1}},
			deletedCameraIDs: []uint{2},
			wantCameraIDs:    []uint{1},
			wantGroupingIDs:  map[uint][]uint{1: {1}},
		},
		{
			testName:           "soft-deleted grouping",
			cameraIDs:          []uint{1, 2},
			groupingIDs:        []uint{1, 2},
			links:              map[uint][]uint{1: {1, 2}, 2: {2}},
			deletedGroupingIDs: []uint{2},
			wantCameraIDs:      []uint{1, 2},
			wantGroupingIDs:    map[uint][]uint{1: {1}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			tenantService := newTestTenantService(t)
			insertTestCameras(t, tenantService, tc.cameraIDs)
			insertTestGroupings(t, tenantService, tc.groupingIDs)
			// Linked before the soft deletes, because AddCameraToGrouping rejects soft-deleted rows.
			linkTestCameras(t, tenantService, tc.links)
			softDeleteTestCameras(t, tenantService, tc.deletedCameraIDs)
			softDeleteTestGroupings(t, tenantService, tc.deletedGroupingIDs)

			cameras, err := tenantService.GetAllCamerasIncludingGroupings(t.Context())
			if err != nil {
				t.Fatalf("Failed to get the cameras: %v", err)
			}

			gotCameraIDs := make([]uint, 0, len(cameras))
			for _, camera := range cameras {
				gotCameraIDs = append(gotCameraIDs, camera.ID)
			}
			if !slices.Equal(gotCameraIDs, tc.wantCameraIDs) {
				t.Fatalf("Expected cameras %v, got %v", tc.wantCameraIDs, gotCameraIDs)
			}

			for _, camera := range cameras {
				// GET /cameras would marshal a nil slice as null instead of [].
				if camera.CameraGroupings == nil {
					t.Errorf("Camera %d: expected an empty grouping slice, got nil", camera.ID)
				}
				gotGroupingIDs := make([]uint, 0, len(camera.CameraGroupings))
				for _, grouping := range camera.CameraGroupings {
					gotGroupingIDs = append(gotGroupingIDs, grouping.ID)
				}
				// The preload doesn't order a camera's groupings.
				slices.Sort(gotGroupingIDs)
				if !slices.Equal(gotGroupingIDs, tc.wantGroupingIDs[camera.ID]) {
					t.Errorf("Camera %d: expected groupings %v, got %v", camera.ID, tc.wantGroupingIDs[camera.ID], gotGroupingIDs)
				}
			}
		})
	}
}
