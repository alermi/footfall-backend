package service

import (
	"context"
	"errors"
	"github.com/alermi/footfall-backend/internal/cameraproxy"
	"github.com/alermi/footfall-backend/internal/config"
	"github.com/alermi/footfall-backend/internal/models"
	"github.com/alermi/footfall-backend/internal/storage"
	"io"
	"slices"
	"sync"
	"testing"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"
)

func doCountEntriesClash(count1 models.CameraDailyCrossCount, count2 models.CameraDailyCrossCount) bool {
	return count1.CameraDailyCrossCountKey == count2.CameraDailyCrossCountKey
}

type mockTenantStore struct{}

func (ts *mockTenantStore) WithTenantTx(ctx context.Context, tenantID uuid.UUID, fn func(tx storage.TenantTx) error) error {
	return fn(nil)
}

type mockActivityRepository struct {
	counts []models.CameraDailyCrossCount
}

func NewMockActivityRepository() *mockActivityRepository {
	return &mockActivityRepository{
		counts: []models.CameraDailyCrossCount{},
	}
}

func (m *mockActivityRepository) UpsertCameraDailyCrossCounts(tx storage.TenantTx, data []models.CameraDailyCrossCount) error {
	for _, newCount := range data {
		replacedData := false
		for i := range m.counts {
			currCount := m.counts[i]
			if !doCountEntriesClash(newCount, currCount) {
				continue
			}
			if currCount.IsFinalized {
				return errors.New("tried to upsert a clashing finalized count")
			}
			m.counts[i] = newCount
			replacedData = true
			break
		}
		if !replacedData {
			m.counts = append(m.counts, newCount)
		}
	}
	return nil
}

func (m *mockActivityRepository) GetCameraDailyCrossCountsInRange(tx storage.TenantTx, cameraID uint, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]models.CameraDailyCrossCount, error) {
	//Left off: adjusting tests for the finalized/non finalized counts
	// Also gotta add tests to make sure we dont re-fetch the finalized counts
	// Also gotta make sure we calculate the finalization correctly

	results := make([]models.CameraDailyCrossCount, 0, 10)

	for _, currCount := range m.counts {
		if currCount.CameraId != cameraID || currCount.CrossType != crossType || currCount.DetectionType != detectionType {
			continue
		}
		// Include start date, exclude end date
		if currCount.Date.Before(startDate) || currCount.Date.AddDays(1).After(endDate) {
			continue
		}

		results = append(results, currCount)
	}
	return results, nil
}

func (m *mockActivityRepository) GetFinalizedCameraDailyCrossCountsInRange(tx storage.TenantTx, cameraID uint, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]models.CameraDailyCrossCount, error) {
	//TODO
	results := make([]models.CameraDailyCrossCount, 0, 10)

	for _, currCount := range m.counts {
		if !currCount.IsFinalized {
			continue
		}
		if currCount.CameraId != cameraID || currCount.CrossType != crossType || currCount.DetectionType != detectionType {
			continue
		}
		// Include start date, exclude end date
		if currCount.Date.Before(startDate) || currCount.Date.AddDays(1).After(endDate) {
			continue
		}

		results = append(results, currCount)
	}
	return results, nil
}

func (m *mockActivityRepository) getTotalNumberOfCountsStored() int {
	return len(m.counts)
}

type mockTenantSecretsStorage struct {
	credentials map[string]models.CameraCredentials
}

func NewMockTenantSecretsStorage() *mockTenantSecretsStorage {
	return &mockTenantSecretsStorage{
		credentials: map[string]models.CameraCredentials{},
	}
}

func (m *mockTenantSecretsStorage) GetCameraCredentials(p2pId string) (models.CameraCredentials, error) {
	if cred, ok := m.credentials[p2pId]; ok {
		return models.CameraCredentials{Username: cred.Username, Password: cred.Password}, nil
	}
	return models.CameraCredentials{}, errors.New("credentials not found")
}
func (m *mockTenantSecretsStorage) StoreCameraCredentials(p2pId string, credentials models.CameraCredentials) error {
	m.credentials[p2pId] = credentials
	return nil
}

func (m *mockTenantSecretsStorage) UpdateCameraCredentials(p2pId string, credentials models.CameraCredentials) error {
	m.credentials[p2pId] = credentials
	return nil
}
func (m *mockTenantSecretsStorage) DeleteCameraCredentials(p2pId string) error {
	delete(m.credentials, p2pId)
	return nil
}
func TestFetchingAllDetectionTypes(t *testing.T) {
	testConfig, err := config.LoadTestConfig()
	if err != nil {
		t.Fatalf("Failed to load test config: %v", err)
	}
	if !testConfig.HasCameraOne() {
		t.Skip("skipping test because camera 1 config is missing")
	}
	activityFetcher := &cameraproxy.CameraSubprocessProxy{}
	startDate := civil.Date{Year: 2025, Month: 1, Day: 1}
	endDate := civil.Date{Year: 2025, Month: 1, Day: 15}
	ctx := context.Background()

	mockSecretsStore := NewMockTenantSecretsStorage()
	mockActivityRepository := NewMockActivityRepository()
	_ = mockSecretsStore.StoreCameraCredentials(testConfig.P2PId1, models.CameraCredentials{Username: testConfig.Username1, Password: testConfig.Password1})
	activityService := NewCameraActivityService(uuid.New(), &mockTenantStore{}, mockActivityRepository, mockSecretsStore)

	testCameraId := uint(1)
	camera := models.Camera{
		ID: testCameraId,
		CameraConnectionConfig: models.CameraConnectionConfig{
			P2pId:            testConfig.P2PId1,
			Port:             testConfig.Port1,
			OemType:          "default",
			Protocol:         "https",
			DdnsIdServerAddr: "",
			P2pType:          "tutk",
		},
	}

	tenantService := TenantService{tenantSecrets: mockSecretsStore}
	fetchRequest, err := tenantService.BuildUniformActivityFetchParams([]models.Camera{camera}, startDate, endDate, models.AllDetectionTypes, models.AllCrossTypes)
	if err != nil {
		t.Fatalf("could not build uniform activity fetch params: %v", err)
	}
	fetchOutput, err := activityService.FetchMissingActivity(ctx, fetchRequest, activityFetcher)
	if err != nil {
		t.Fatalf("could not fetch missing activity: %v", err)
	}

	if err = activityService.StoreFetchedActivity(ctx, fetchOutput.ActivityFetchResults, func(date civil.Date) bool { return false }); err != nil {
		t.Fatalf("could not store activity data: %v", err)
	}

	numDays := endDate.DaysSince(startDate)
	numExpectedStoredDates := numDays * len(models.AllCrossTypes) * len(models.AllDetectionTypes)
	totalStoredCounts := mockActivityRepository.getTotalNumberOfCountsStored()
	if totalStoredCounts != numExpectedStoredDates {
		t.Errorf("Expected %d stored counts, but found %d", numExpectedStoredDates, totalStoredCounts)
	}

	for i := 0; i < numDays; i++ {
		date := startDate.AddDays(i)
		for _, detectionType := range models.AllDetectionTypes {
			foundCrossIn := false
			foundCrossOut := false
			crossInCount := models.CameraDailyCrossCount{
				CameraDailyCrossCountKey: models.CameraDailyCrossCountKey{
					CameraId:      testCameraId,
					Date:          date,
					DetectionType: detectionType,
					CrossType:     models.CrossTypeIn,
				},
				HourlyData:  mockReturnedData,
				IsFinalized: false,
			}
			crossOutCount := models.CameraDailyCrossCount{
				CameraDailyCrossCountKey: models.CameraDailyCrossCountKey{
					CameraId:      testCameraId,
					Date:          date,
					DetectionType: detectionType,
					CrossType:     models.CrossTypeOut,
				},
				HourlyData:  mockReturnedData,
				IsFinalized: false,
			}
			for _, currCount := range mockActivityRepository.counts {
				if doCountEntriesClash(crossInCount, currCount) {
					foundCrossIn = true
				}
				if doCountEntriesClash(crossOutCount, currCount) {
					foundCrossOut = true
				}
				if len(currCount.HourlyData) != 24 {
					t.Errorf("Expected 24 hourly data values, got %d", len(currCount.HourlyData))
				}
			}
			if !foundCrossIn {
				t.Errorf("Expected to find cross in count for %v, but didn't", date)
			}
			if !foundCrossOut {
				t.Errorf("Expected to find cross out count for %v, but didn't", date)
			}
		}
	}
}

func TestLargeDateRangeFetch(t *testing.T) {
	testConfig, err := config.LoadTestConfig()
	if err != nil {
		t.Fatalf("Failed to load test config: %v", err)
	}
	if !testConfig.HasCameraOne() {
		t.Skip("skipping test because camera 1 config is missing")
	}
	activityFetcher := &cameraproxy.CameraSubprocessProxy{}
	startDate := civil.Date{Year: 2024, Month: 1, Day: 1}
	endDate := civil.Date{Year: 2025, Month: 1, Day: 1}
	ctx := context.Background()

	mockSecretsStore := NewMockTenantSecretsStorage()
	mockActivityRepository := NewMockActivityRepository()
	_ = mockSecretsStore.StoreCameraCredentials(testConfig.P2PId1, models.CameraCredentials{Username: testConfig.Username1, Password: testConfig.Password1})
	activityService := NewCameraActivityService(uuid.New(), &mockTenantStore{}, mockActivityRepository, mockSecretsStore)

	testDetectionType := models.DetectionTypePerson
	testCameraId := uint(1)
	camera := models.Camera{
		ID: testCameraId,
		CameraConnectionConfig: models.CameraConnectionConfig{
			P2pId:            testConfig.P2PId1,
			Port:             testConfig.Port1,
			OemType:          "default",
			Protocol:         "https",
			DdnsIdServerAddr: "",
			P2pType:          "tutk",
		},
	}

	tenantService := TenantService{tenantSecrets: mockSecretsStore}
	fetchRequest, err := tenantService.BuildUniformActivityFetchParams([]models.Camera{camera}, startDate, endDate, []models.DetectionType{testDetectionType}, models.AllCrossTypes)
	if err != nil {
		t.Fatalf("could not build uniform activity fetch params: %v", err)
	}
	fetchOutput, err := activityService.FetchMissingActivity(ctx, fetchRequest, activityFetcher)
	if err != nil {
		t.Fatalf("could not fetch missing activity: %v", err)
	}

	if err = activityService.StoreFetchedActivity(ctx, fetchOutput.ActivityFetchResults, func(date civil.Date) bool { return false }); err != nil {
		t.Fatalf("could not store activity data: %v", err)
	}

	numDays := endDate.DaysSince(startDate)
	numExpectedStoredDates := numDays * 2
	totalStoredCounts := mockActivityRepository.getTotalNumberOfCountsStored()
	if totalStoredCounts != numExpectedStoredDates {
		t.Errorf("Expected %d stored counts, but found %d", numExpectedStoredDates, totalStoredCounts)
	}

	for i := 0; i < numDays; i++ {
		date := startDate.AddDays(i)

		foundCrossIn := false
		foundCrossOut := false
		crossInCount := models.CameraDailyCrossCount{
			CameraDailyCrossCountKey: models.CameraDailyCrossCountKey{
				CameraId:      testCameraId,
				Date:          date,
				DetectionType: testDetectionType,
				CrossType:     models.CrossTypeIn,
			},
			HourlyData:  mockReturnedData,
			IsFinalized: false,
		}
		crossOutCount := models.CameraDailyCrossCount{
			CameraDailyCrossCountKey: models.CameraDailyCrossCountKey{
				CameraId:      testCameraId,
				Date:          date,
				DetectionType: testDetectionType,
				CrossType:     models.CrossTypeOut,
			},
			HourlyData:  mockReturnedData,
			IsFinalized: false,
		}
		for _, currCount := range mockActivityRepository.counts {
			if doCountEntriesClash(crossInCount, currCount) {
				foundCrossIn = true
			}
			if doCountEntriesClash(crossOutCount, currCount) {
				foundCrossOut = true
			}
			if len(currCount.HourlyData) != 24 {
				t.Errorf("Expected 24 hourly data values, got %d", len(currCount.HourlyData))
			}
		}
		if !foundCrossIn {
			t.Errorf("Expected to find cross in count for %v, but didn't", date)
		}
		if !foundCrossOut {
			t.Errorf("Expected to find cross out count for %v, but didn't", date)
		}
	}
}

type mockClientFactory struct {
	failOn             civil.Date
	createdClients     []*mockClient
	createdClientMutex sync.Mutex
}

func (c *mockClientFactory) NewCameraClient(ctx context.Context, cameraConnectionConfig models.CameraConnectionConfig) (cameraproxy.CameraActivityClient, error) {
	c.createdClientMutex.Lock()
	defer c.createdClientMutex.Unlock()
	client := &mockClient{camera: cameraConnectionConfig, failOn: c.failOn}
	c.createdClients = append(c.createdClients, client)
	return client, nil
}

func (c *mockClientFactory) getTotalFetchCount() int {
	c.createdClientMutex.Lock()
	defer c.createdClientMutex.Unlock()
	total := 0
	for _, client := range c.createdClients {
		client.mu.Lock()
		total += client.fetchCount
		client.mu.Unlock()
	}
	return total
}

func (c *mockClientFactory) getNumClientsCreated() int {
	c.createdClientMutex.Lock()
	defer c.createdClientMutex.Unlock()
	return len(c.createdClients)
}

var mockReturnedData = []int32{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24}
var mockInitialData = []int32{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}

// mock camera handler that can simulate EOF for a specific date once, then succeed
type mockClient struct {
	camera     models.CameraConnectionConfig
	failOn     civil.Date
	failed     bool
	fetchCount int
	mu         sync.Mutex
}

func (m *mockClient) GetCameraConnectionConfig() models.CameraConnectionConfig     { return m.camera }
func (m *mockClient) Connect(ctx context.Context, username, password string) error { return nil }
func (m *mockClient) Disconnect(ctx context.Context) error                         { return nil }
func (m *mockClient) FetchCrossCountingDailyStat(ctx context.Context, date civil.Date, det models.DetectionType, cross models.CrossType, _ time.Duration) ([]int32, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if date == m.failOn && !m.failed {
		m.failed = true
		return nil, io.EOF
	}
	m.fetchCount++
	return mockReturnedData, nil
}
func (m *mockClient) DestroyDevice(ctx context.Context) error {
	return nil
}
func TestFetchWithEOFRetry(t *testing.T) {
	startDate := civil.Date{Year: 2025, Month: 9, Day: 2}
	endDate := civil.Date{Year: 2025, Month: 9, Day: 9} // exclusive
	ctx := context.Background()

	mockSecretsStore := NewMockTenantSecretsStorage()
	mockActivityRepository := NewMockActivityRepository()
	mockTenantStore := &mockTenantStore{}
	activityService := NewCameraActivityService(uuid.New(), mockTenantStore, mockActivityRepository, mockSecretsStore)

	cameraConfig := models.CameraConnectionConfig{P2pId: "p2p", Port: 0}
	_ = mockSecretsStore.StoreCameraCredentials(cameraConfig.P2pId, models.CameraCredentials{Username: "u", Password: "p"})
	testDetectionType := models.DetectionTypePerson
	testCameraID := uint(1)
	camera := models.Camera{
		CameraConnectionConfig: cameraConfig,
		ID:                     testCameraID,
	}

	clientFactory := mockClientFactory{
		failOn: civil.Date{Year: 2025, Month: 9, Day: 7},
	}
	activityFetcher := cameraproxy.NewActivityFetcher(clientFactory.NewCameraClient)
	tenantService := TenantService{tenantSecrets: mockSecretsStore}
	fetchRequest, err := tenantService.BuildUniformActivityFetchParams([]models.Camera{camera}, startDate, endDate, []models.DetectionType{testDetectionType}, models.AllCrossTypes)
	if err != nil {
		t.Fatalf("could not build uniform activity fetch params: %v", err)
	}
	fetchOutput, err := activityService.FetchMissingActivity(ctx, fetchRequest, activityFetcher)
	if err != nil {
		t.Fatalf("could not fetch missing activity: %v", err)
	}

	if err = activityService.StoreFetchedActivity(ctx, fetchOutput.ActivityFetchResults, func(date civil.Date) bool { return false }); err != nil {
		t.Fatalf("could not store activity data: %v", err)
	}

	numDays := endDate.DaysSince(startDate)
	numExpectedStoredDates := numDays * 2
	totalStoredCounts := mockActivityRepository.getTotalNumberOfCountsStored()
	if totalStoredCounts != numExpectedStoredDates {
		t.Errorf("Expected %d stored counts, but found %d", numExpectedStoredDates, totalStoredCounts)
	}

	if clientFactory.getNumClientsCreated() != 1 {
		t.Errorf("Expected to have created one client, but created %d", clientFactory.getNumClientsCreated())
	}

	for i := 0; i < numDays; i++ {
		date := startDate.AddDays(i)

		foundCrossIn := false
		foundCrossOut := false
		crossInCount := models.CameraDailyCrossCount{
			CameraDailyCrossCountKey: models.CameraDailyCrossCountKey{
				CameraId:      testCameraID,
				Date:          date,
				DetectionType: testDetectionType,
				CrossType:     models.CrossTypeIn,
			},
			HourlyData:  mockReturnedData,
			IsFinalized: false,
		}
		crossOutCount := models.CameraDailyCrossCount{
			CameraDailyCrossCountKey: models.CameraDailyCrossCountKey{
				CameraId:      testCameraID,
				Date:          date,
				DetectionType: testDetectionType,
				CrossType:     models.CrossTypeOut,
			},
			HourlyData:  mockReturnedData,
			IsFinalized: false,
		}
		for _, currCount := range mockActivityRepository.counts {
			if doCountEntriesClash(crossInCount, currCount) {
				foundCrossIn = true
			}
			if doCountEntriesClash(crossOutCount, currCount) {
				foundCrossOut = true
			}
			if len(currCount.HourlyData) != 24 {
				t.Errorf("Expected 24 hourly data values, got %d", len(currCount.HourlyData))
			}
		}
		if !foundCrossIn {
			t.Errorf("Expected to find cross in count for %v, but didn't", date)
		}
		if !foundCrossOut {
			t.Errorf("Expected to find cross out count for %v, but didn't", date)
		}
	}
}

func TestFetchingFinalizedCounts(t *testing.T) {
	startDate := civil.Date{Year: 2025, Month: 9, Day: 2}
	endDate := civil.Date{Year: 2025, Month: 9, Day: 4} // exclusive
	ctx := context.Background()

	mockSecretsStore := NewMockTenantSecretsStorage()
	mockActivityRepository := NewMockActivityRepository()
	mockTenantStore := &mockTenantStore{}
	activityService := NewCameraActivityService(uuid.New(), mockTenantStore, mockActivityRepository, mockSecretsStore)

	cameraConfig := models.CameraConnectionConfig{P2pId: "p2p", Port: 0}
	_ = mockSecretsStore.StoreCameraCredentials(cameraConfig.P2pId, models.CameraCredentials{Username: "u", Password: "p"})
	testDetectionType := models.DetectionTypePerson
	testCameraId := uint(1)
	camera := models.Camera{
		ID:                     testCameraId,
		CameraConnectionConfig: cameraConfig,
	}
	clientFactory := mockClientFactory{}
	activityFetcher := cameraproxy.NewActivityFetcher(clientFactory.NewCameraClient)

	// Insert some fake finalized and non finalized counts
	mockActivityRepository.counts = []models.CameraDailyCrossCount{
		{
			HourlyData:  mockInitialData,
			IsFinalized: true,
			CameraDailyCrossCountKey: models.CameraDailyCrossCountKey{
				CameraId:      testCameraId,
				Date:          civil.Date{Year: 2025, Month: 9, Day: 2},
				DetectionType: testDetectionType,
				CrossType:     models.CrossTypeIn,
			},
		},
		{
			HourlyData:  mockInitialData,
			IsFinalized: false,
			CameraDailyCrossCountKey: models.CameraDailyCrossCountKey{
				CameraId:      testCameraId,
				Date:          civil.Date{Year: 2025, Month: 9, Day: 2},
				DetectionType: testDetectionType,
				CrossType:     models.CrossTypeOut,
			},
		},
	}

	expectedFetchCount := 3 // number of non finalized counts in the range + the empty counts (2 per day)

	// After fetch, only the 02/09/2025 should be finalized
	finalizer := func(date civil.Date) bool {
		return date.Compare(civil.Date{Year: 2025, Month: 9, Day: 2}) == 0
	}
	// Validate that on fetch, only empty and non finalized counts are fetched and stored
	tenantService := TenantService{tenantSecrets: mockSecretsStore}
	fetchRequest, err := tenantService.BuildUniformActivityFetchParams([]models.Camera{camera}, startDate, endDate, []models.DetectionType{testDetectionType}, models.AllCrossTypes)
	if err != nil {
		t.Fatalf("could not build uniform activity fetch params: %v", err)
	}
	fetchOutput, err := activityService.FetchMissingActivity(ctx, fetchRequest, activityFetcher)
	if err != nil {
		t.Fatalf("could not fetch missing activity: %v", err)
	}

	if err = activityService.StoreFetchedActivity(ctx, fetchOutput.ActivityFetchResults, finalizer); err != nil {
		t.Fatalf("could not store activity data: %v", err)
	}

	numDays := endDate.DaysSince(startDate)
	numExpectedStoredDates := numDays * 2
	totalStoredCounts := mockActivityRepository.getTotalNumberOfCountsStored()
	if totalStoredCounts != numExpectedStoredDates {
		t.Errorf("Expected %d stored counts, but found %d", numExpectedStoredDates, totalStoredCounts)
	}
	if clientFactory.getTotalFetchCount() != expectedFetchCount {
		t.Errorf("Expected %d fetch counts, but found %d", expectedFetchCount, clientFactory.getTotalFetchCount())
	}

	if clientFactory.getNumClientsCreated() != 1 {
		t.Errorf("Expected to have created one client, but created %d", clientFactory.getNumClientsCreated())
	}

	for _, currCount := range mockActivityRepository.counts {
		if len(currCount.HourlyData) != 24 {
			t.Errorf("Expected 24 hourly data values, got %d", len(currCount.HourlyData))
		}

		switch currCount.Date {
		case civil.Date{Year: 2025, Month: 9, Day: 2}:
			if !currCount.IsFinalized {
				t.Errorf("Expected finalized count for 02/09/2025, but found %v", currCount.Date)
			}
			// Since the cross in count was finalized to begin with, only cross out should have been overwritten
			switch currCount.CrossType {
			case models.CrossTypeIn:
				if !slices.Equal(currCount.HourlyData, mockInitialData) {
					t.Errorf("Expected mock returned data for 02/09/2025, but got %v", currCount.HourlyData)
				}
			case models.CrossTypeOut:
				if !slices.Equal(currCount.HourlyData, mockReturnedData) {
					t.Errorf("Expected mock returned data for 02/09/2025, but got %v", currCount.HourlyData)
				}
			}

		case civil.Date{Year: 2025, Month: 9, Day: 3}:
			if currCount.IsFinalized {
				t.Errorf("Expected non finalized count for 03/09/2025, but found %v", currCount.Date)
			}
			if !slices.Equal(currCount.HourlyData, mockReturnedData) {
				t.Errorf("Expected mock returned data for 03/09/2025, but got %v", currCount.HourlyData)
			}
		default:
			t.Errorf("Expected count for date %v", currCount.Date)

		}
	}
}
