package service

import (
	"context"
	"errors"
	"github.com/alermi/footfall-backend/internal/cameraproxy"
	"github.com/alermi/footfall-backend/internal/camerastatus"
	"github.com/alermi/footfall-backend/internal/models"
	"github.com/alermi/footfall-backend/internal/storage"
	"reflect"
	"testing"
	"time"

	"cloud.google.com/go/civil"
)

var _ tenantRepository = (*mockTenantRepository)(nil)

type mockTenantRepository struct {
	GetAllCameraGroupsFunc                       func(tx storage.TenantTx) ([]models.CameraGrouping, error)
	GetAllCamerasFunc                            func(tx storage.TenantTx) ([]models.Camera, error)
	GetAllCameraDailyCrossCountsInRangeFunc      func(tx storage.TenantTx, startDate civil.Date, endDate civil.Date) ([]models.CameraDailyCrossCount, error)
	GetAllCameraGroupDailyCrossCountsInRangeFunc func(tx storage.TenantTx, groupingID uint, startDate civil.Date, endDate civil.Date) ([]models.CameraDailyCrossCount, error)
	InsertCameraGroupingFunc                     func(tx storage.TenantTx, cameraGrouping *models.CameraGrouping) error
	InsertCameraFunc                             func(tx storage.TenantTx, camera *models.Camera) error
	ModifyCameraFunc                             func(tx storage.TenantTx, cameraID uint, modifyRequest storage.ModifyCameraRepositoryRequest) error
	DeleteCameraFunc                             func(tx storage.TenantTx, cameraID uint) error
	GetCameraByIdFunc                            func(tx storage.TenantTx, cameraId uint) (*models.Camera, error)
}

func (m *mockTenantRepository) GetAllCameraGroups(tx storage.TenantTx) ([]models.CameraGrouping, error) {
	if m.GetAllCameraGroupsFunc != nil {
		return m.GetAllCameraGroupsFunc(tx)
	}
	return nil, nil
}

func (m *mockTenantRepository) GetAllCameras(tx storage.TenantTx) ([]models.Camera, error) {
	if m.GetAllCamerasFunc != nil {
		return m.GetAllCamerasFunc(tx)
	}
	return nil, nil
}

func (m *mockTenantRepository) GetAllCameraDailyCrossCountsInRange(tx storage.TenantTx, startDate civil.Date, endDate civil.Date) ([]models.CameraDailyCrossCount, error) {
	if m.GetAllCameraDailyCrossCountsInRangeFunc != nil {
		return m.GetAllCameraDailyCrossCountsInRangeFunc(tx, startDate, endDate)
	}
	return nil, nil
}

func (m *mockTenantRepository) GetAllCameraGroupDailyCrossCountsInRange(tx storage.TenantTx, groupingID uint, startDate civil.Date, endDate civil.Date) ([]models.CameraDailyCrossCount, error) {
	if m.GetAllCameraGroupDailyCrossCountsInRangeFunc != nil {
		return m.GetAllCameraGroupDailyCrossCountsInRangeFunc(tx, groupingID, startDate, endDate)
	}
	return nil, nil
}

func (m *mockTenantRepository) InsertCameraGrouping(tx storage.TenantTx, cameraGrouping *models.CameraGrouping) error {
	if m.InsertCameraGroupingFunc != nil {
		return m.InsertCameraGroupingFunc(tx, cameraGrouping)
	}
	return nil
}

func (m *mockTenantRepository) InsertCamera(tx storage.TenantTx, camera *models.Camera) error {
	if m.InsertCameraFunc != nil {
		return m.InsertCameraFunc(tx, camera)
	}
	return nil
}
func (m *mockTenantRepository) ModifyCamera(tx storage.TenantTx, cameraID uint, modifyRequest storage.ModifyCameraRepositoryRequest) error {
	if m.ModifyCameraFunc != nil {
		return m.ModifyCameraFunc(tx, cameraID, modifyRequest)
	}
	return nil
}

func (m *mockTenantRepository) DeleteCamera(tx storage.TenantTx, cameraID uint) error {
	if m.DeleteCameraFunc != nil {
		return m.DeleteCameraFunc(tx, cameraID)
	}
	return nil
}

func (m *mockTenantRepository) GetCameraById(tx storage.TenantTx, cameraId uint) (*models.Camera, error) {
	if m.GetCameraByIdFunc != nil {
		return m.GetCameraByIdFunc(tx, cameraId)
	}
	return nil, nil
}

func TestInitialization(t *testing.T) {
	tests := []struct {
		testName string
		cameras  []models.Camera
	}{
		{
			"single camera",
			[]models.Camera{
				{ID: 1},
			},
		},
		{
			"no cameras",
			[]models.Camera{},
		},
		{
			"multiple cameras",
			[]models.Camera{
				{ID: 1},
				{ID: 3},
				{ID: 5},
				{ID: 9},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			cameras := tc.cameras
			tenantRepository := mockTenantRepository{
				GetAllCamerasFunc: func(tx storage.TenantTx) ([]models.Camera, error) {
					return cameras, nil
				},
			}

			tenantService := TenantService{
				cameraStatusMap:  camerastatus.NewCameraStatusMap(),
				tenantStore:      &mockTenantStore{},
				tenantRepository: &tenantRepository,
			}

			initializeStartTimestamp := time.Now()
			if err := tenantService.Initialize(t.Context()); err != nil {
				t.Fatalf("Failed to initialize: %v", err)
			}
			initializeEndTimestamp := time.Now()

			statusMapEnties := tenantService.GetAllCamerasStatus()

			if len(statusMapEnties) != len(cameras) {
				t.Errorf("Status map does not contain the same amount of unique entries in the cameras slice")
			}

			for _, statusEntry := range statusMapEnties {
				if statusEntry.LastUpdated.Before(initializeStartTimestamp) || statusEntry.LastUpdated.After(initializeEndTimestamp) {
					t.Errorf("Unexpected last updated value: %v. Start timestamp: %v, End timestamp: %v", statusEntry.LastUpdated, initializeStartTimestamp, initializeEndTimestamp)
				}

				if statusEntry.State != camerastatus.StatusUnknown {
					t.Errorf("Unexpected camera status after initialization: %d", statusEntry.State)
				}
				found := false
				for _, camera := range cameras {
					if camera.ID == statusEntry.CameraID {
						found = true
						break
					}
				}
				if found == false {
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
		initCameras      []models.Camera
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
			initCameras:      []models.Camera{{ID: 1}},
			fetchResults:     []cameraproxy.ActivityFetchResult{},
			summaries:        []cameraproxy.CameraSummary{{CameraID: 1, ConnectionError: "timeout"}},
			expectedStatuses: map[uint]camerastatus.State{1: camerastatus.StatusDisconnected},
		},
		{
			testName:         "Camera Fetch Error",
			fetchRequest:     ActivityFetchParams{CameraFetchCriterias: []CameraFetchCriteria{{CameraID: 2}}},
			initCameras:      []models.Camera{{ID: 2}},
			fetchResults:     []cameraproxy.ActivityFetchResult{},
			summaries:        []cameraproxy.CameraSummary{{CameraID: 2, FetchErrors: []string{"bad data"}, SuccessfulFetches: 0}},
			expectedStatuses: map[uint]camerastatus.State{2: camerastatus.StatusFetchError},
		},
		{
			testName:         "Camera Success",
			fetchRequest:     ActivityFetchParams{CameraFetchCriterias: []CameraFetchCriteria{{CameraID: 3}}},
			initCameras:      []models.Camera{{ID: 3}},
			fetchResults:     []cameraproxy.ActivityFetchResult{},
			summaries:        []cameraproxy.CameraSummary{{CameraID: 3, SuccessfulFetches: 1}},
			expectedStatuses: map[uint]camerastatus.State{3: camerastatus.StatusConnected},
		},
		{
			testName:         "Partial Success",
			fetchRequest:     ActivityFetchParams{CameraFetchCriterias: []CameraFetchCriteria{{CameraID: 4}}},
			initCameras:      []models.Camera{{ID: 4}},
			fetchResults:     []cameraproxy.ActivityFetchResult{},
			summaries:        []cameraproxy.CameraSummary{{CameraID: 4, FetchErrors: []string{"timeout on day 1"}, SuccessfulFetches: 2}},
			expectedStatuses: map[uint]camerastatus.State{4: camerastatus.StatusConnected},
		},
		{
			testName:         "No Activity To Fetch",
			fetchRequest:     ActivityFetchParams{CameraFetchCriterias: []CameraFetchCriteria{{CameraID: 5}}},
			initCameras:      []models.Camera{{ID: 5}},
			fetchResults:     []cameraproxy.ActivityFetchResult{},
			summaries:        []cameraproxy.CameraSummary{{CameraID: 5, FetchErrors: []string{}, SuccessfulFetches: 0}},
			expectedStatuses: map[uint]camerastatus.State{5: camerastatus.StatusConnected},
		},
		{
			testName:         "Empty Fetch Request",
			fetchRequest:     ActivityFetchParams{CameraFetchCriterias: []CameraFetchCriteria{}},
			initCameras:      []models.Camera{{ID: 6}},
			fetchResults:     []cameraproxy.ActivityFetchResult{},
			summaries:        []cameraproxy.CameraSummary{},
			expectedStatuses: map[uint]camerastatus.State{6: camerastatus.StatusUnknown},
		},
		{
			testName:     "Multiple Cameras Mixed States",
			fetchRequest: ActivityFetchParams{CameraFetchCriterias: []CameraFetchCriteria{{CameraID: 7}, {CameraID: 8}, {CameraID: 9}}},
			initCameras:  []models.Camera{{ID: 7}, {ID: 8}, {ID: 9}},
			fetchResults: []cameraproxy.ActivityFetchResult{},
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
			testName:     "Fetch For Uninitialized Camera",
			fetchRequest: ActivityFetchParams{CameraFetchCriterias: []CameraFetchCriteria{{CameraID: 99}}},
			initCameras:  []models.Camera{{ID: 1}},
			fetchResults: []cameraproxy.ActivityFetchResult{},
			summaries:    []cameraproxy.CameraSummary{{CameraID: 99, SuccessfulFetches: 1}},
			expectedStatuses: map[uint]camerastatus.State{
				1:  camerastatus.StatusUnknown,
				99: camerastatus.StatusConnected,
			},
		},
		{
			testName:         "Fetch Orchestration Error",
			fetchRequest:     ActivityFetchParams{CameraFetchCriterias: []CameraFetchCriteria{{CameraID: 1}}},
			initCameras:      []models.Camera{{ID: 1}},
			mockFetchError:   errors.New("proxy down"),
			expectError:      true,
			expectedStatuses: map[uint]camerastatus.State{1: camerastatus.StatusUnknown},
		},
		{
			testName:         "Store Fetched Activity Error",
			fetchRequest:     ActivityFetchParams{CameraFetchCriterias: []CameraFetchCriteria{{CameraID: 2}}},
			initCameras:      []models.Camera{{ID: 2}},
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

			tenantRepository := mockTenantRepository{
				GetAllCamerasFunc: func(tx storage.TenantTx) ([]models.Camera, error) {
					return tc.initCameras, nil
				},
			}

			tenantService := TenantService{
				cameraStatusMap:       camerastatus.NewCameraStatusMap(),
				tenantStore:           &mockTenantStore{},
				tenantRepository:      &tenantRepository,
				cameraActivityService: &mockCameraActivityService,
			}

			if err := tenantService.Initialize(t.Context()); err != nil {
				t.Fatalf("Failed to init tenant service: %v", err)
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
