package service

import (
	"context"
	"errors"
	"go-listen/internal/cameraclient"
	"go-listen/internal/config"
	"go-listen/internal/models"
	"go-listen/internal/rssdkwrapper"
	"go-listen/internal/storage"
	"io"
	"testing"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"
)

type mockTenantStore struct{}

func (ts *mockTenantStore) WithTenantTx(ctx context.Context, tenantID uuid.UUID, fn func(tx storage.TenantTx) error) error {
	return fn(nil)
}

type mockActivityRepository struct {
	existingCounts map[uint]map[models.DetectionType]map[models.CrossType]map[civil.Date][]int32
}

func NewMockActivityRepository() *mockActivityRepository {
	return &mockActivityRepository{
		existingCounts: map[uint]map[models.DetectionType]map[models.CrossType]map[civil.Date][]int32{},
	}
}

func (m *mockActivityRepository) UpsertCameraDailyCrossCounts(tx storage.TenantTx, data []*models.CameraDailyCrossCount) error {
	for _, d := range data {
		if d == nil {
			continue
		}
		if _, ok := m.existingCounts[d.CameraId]; !ok {
			m.existingCounts[d.CameraId] = map[models.DetectionType]map[models.CrossType]map[civil.Date][]int32{}
		}
		if _, ok := m.existingCounts[d.CameraId][d.DetectionType]; !ok {
			m.existingCounts[d.CameraId][d.DetectionType] = map[models.CrossType]map[civil.Date][]int32{}
		}
		if _, ok := m.existingCounts[d.CameraId][d.DetectionType][d.CrossType]; !ok {
			m.existingCounts[d.CameraId][d.DetectionType][d.CrossType] = map[civil.Date][]int32{}
		}
		m.existingCounts[d.CameraId][d.DetectionType][d.CrossType][d.Date] = d.HourlyData
	}
	return nil
}

func (m *mockActivityRepository) GetCameraDailyCrossCountsInRange(tx storage.TenantTx, cameraID uint, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]models.CameraDailyCrossCount, error) {
	var res []models.CameraDailyCrossCount
	byCamera := m.existingCounts[cameraID]
	if byCamera == nil {
		return res, nil
	}
	byDet := byCamera[detectionType]
	if byDet == nil {
		return res, nil
	}
	byCross := byDet[crossType]
	if byCross == nil {
		return res, nil
	}
	for d := startDate; d.Compare(endDate) == -1; d = d.AddDays(1) {
		if byCross[d] != nil {
			res = append(res, models.CameraDailyCrossCount{Date: d, HourlyData: byCross[d]})
		}
	}
	return res, nil
}

func (m *mockActivityRepository) GetFinalizedCameraDailyCrossCountsInRange(tx storage.TenantTx, cameraID uint, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]models.CameraDailyCrossCount, error) {
	//TODO
	return nil, nil
}

type mockTenantSecretsStorage struct {
	credentials map[string]struct{ username, password string }
}

func NewMockTenantSecretsStorage() *mockTenantSecretsStorage {
	return &mockTenantSecretsStorage{
		credentials: map[string]struct{ username, password string }{},
	}
}

func (m *mockTenantSecretsStorage) GetCameraCredentials(p2pId string) (string, string, error) {
	if cred, ok := m.credentials[p2pId]; ok {
		return cred.username, cred.password, nil
	}
	return "", "", errors.New("credentials not found")
}
func (m *mockTenantSecretsStorage) SetCameraCredentials(p2pId, username, password string) {
	m.credentials[p2pId] = struct{ username, password string }{username: username, password: password}
}

func TestLargeDateRangeFetch(t *testing.T) {
	testConfig, err := config.LoadTestConfig()
	if err != nil {
		t.Fatalf("Failed to load test config: %v", err)
	}
	deviceCommunicator := &rssdkwrapper.SDKAdapter{}
	deviceCommunicator.Init()
	startDate := civil.Date{Year: 2024, Month: 1, Day: 1}
	endDate := civil.Date{Year: 2025, Month: 1, Day: 1}
	ctx := context.Background()

	mockSecretsStore := NewMockTenantSecretsStorage()
	mockActivityRepository := NewMockActivityRepository()
	mockSecretsStore.SetCameraCredentials(testConfig.P2PId1, testConfig.Username1, testConfig.Password1)
	activityService := NewCameraActivityService(uuid.New(), &mockTenantStore{}, mockActivityRepository, mockSecretsStore)

	testCameraId := uint(1)
	camera := models.CameraConnectionConfig{
		P2pId:            testConfig.P2PId1,
		Port:             testConfig.Port1,
		OemType:          "default",
		Protocol:         "https",
		DdnsIdServerAddr: "",
		P2pType:          "tutk",
	}
	cameraClient, err := cameraclient.NewCameraClient(ctx, camera, deviceCommunicator)
	if err != nil {
		t.Fatalf("could not create a new camera client: %v", err)
	}
	defer cameraClient.DestroyDevice(ctx)
	err = activityService.FillMissingCCActivity(ctx, testCameraId, cameraClient, startDate, endDate, models.DetectionTypePerson)
	if err != nil {
		t.Fatalf("could not fill missing activity: %v", err)
	}

	byCamera := mockActivityRepository.existingCounts[testCameraId]
	if byCamera == nil {
		t.Fatalf("Expected stored counts for camera %d, found none", testCameraId)
	}
	if len(byCamera) != 1 {
		t.Fatalf("Expected 1 detection type, got %d", len(byCamera))
	}
	byDet := byCamera[models.DetectionTypePerson]
	if byDet == nil {
		t.Fatalf("Expected stored counts for detection type %s, found none", models.DetectionTypePerson)
	}
	if len(byDet) != 2 {
		t.Fatalf("Expected 2 cross types, got %d", len(byDet))
	}
	for _, crossType := range []models.CrossType{models.CrossTypeIn, models.CrossTypeOut} {
		storedCounts := byDet[crossType]
		if storedCounts == nil {
			t.Fatalf("Expected stored counts for cross type %s, found none", crossType)
		}
		numDays := endDate.DaysSince(startDate)
		if len(storedCounts) != numDays {
			t.Errorf("Expected %d counts, got %d", numDays, len(storedCounts))
		}
		for i := 0; i < numDays; i++ {
			date := startDate.AddDays(i)

			if val, ok := storedCounts[date]; !ok {
				t.Errorf("Expected count for %v, got none", date)
			} else {
				if len(val) != 24 {
					t.Errorf("Expected 24 counts, got %d", len(val))
				}
			}
		}
	}

}

// mock camera handler that can simulate EOF for a specific date once, then succeed
type mockHandler struct {
	camera models.CameraConnectionConfig
	failOn civil.Date
	failed bool
}

func (m *mockHandler) GetCameraConnectionConfig() models.CameraConnectionConfig     { return m.camera }
func (m *mockHandler) Connect(ctx context.Context, username, password string) error { return nil }
func (m *mockHandler) Disconnect(ctx context.Context) error                         { return nil }
func (m *mockHandler) FetchCrossCountingDailyStat(ctx context.Context, date civil.Date, det models.DetectionType, cross models.CrossType, _ time.Duration) ([]int32, error) {
	if date == m.failOn && !m.failed {
		m.failed = true
		return nil, io.EOF
	}
	return make([]int32, 24), nil
}

func TestFetchWithEOFRetry(t *testing.T) {
	startDate := civil.Date{Year: 2025, Month: 9, Day: 2}
	endDate := civil.Date{Year: 2025, Month: 9, Day: 9} // exclusive
	ctx := context.Background()

	mockSecretsStore := NewMockTenantSecretsStorage()
	mockActivityRepository := NewMockActivityRepository()
	activityService := NewCameraActivityService(uuid.New(), &mockTenantStore{}, mockActivityRepository, mockSecretsStore)

	cameraID := uint(1)
	cam := models.CameraConnectionConfig{P2pId: "p2p", Port: 0}
	mockSecretsStore.SetCameraCredentials(cam.P2pId, "u", "p")

	mh := &mockHandler{camera: cam, failOn: civil.Date{Year: 2025, Month: 9, Day: 7}}

	if err := activityService.FillMissingCCActivity(ctx, cameraID, mh, startDate, endDate, models.DetectionTypePerson); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	byCamera := mockActivityRepository.existingCounts[cameraID]
	if byCamera == nil {
		t.Fatalf("no data stored for camera")
	}
	byDet := byCamera[models.DetectionTypePerson]
	if byDet == nil {
		t.Fatalf("no data stored for detection type")
	}
	for _, crossType := range []models.CrossType{models.CrossTypeIn, models.CrossTypeOut} {
		stored := byDet[crossType]
		if stored == nil {
			t.Fatalf("no data for cross type %v", crossType)
		}
		// expect all 7 days inserted since EOF happens once and then succeeds on retry
		wantDays := endDate.DaysSince(startDate)
		if len(stored) != wantDays {
			t.Fatalf("expected %d days, got %d", wantDays, len(stored))
		}
		for d := startDate; d.Compare(endDate) == -1; d = d.AddDays(1) {
			vals, ok := stored[d]
			if !ok {
				t.Fatalf("missing data for %v", d)
			}
			if len(vals) != 24 {
				t.Fatalf("expected 24 hourly values, got %d", len(vals))
			}
		}
	}
}
