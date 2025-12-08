package activitymanager

import (
	"context"
	"errors"
	"go-listen/internal/cameraactivity"
	"go-listen/internal/models"
	"go-listen/internal/rssdkwrapper"
	"io"
	"os"
	"strconv"
	"testing"
	"time"

	"cloud.google.com/go/civil"
)

type mockTenantStorage struct {
	existingCounts map[uint]map[models.DetectionType]map[models.CrossType]map[civil.Date][]int32
}

func NewMockTenantStorage() *mockTenantStorage {
	return &mockTenantStorage{
		existingCounts: map[uint]map[models.DetectionType]map[models.CrossType]map[civil.Date][]int32{},
	}
}

func (m *mockTenantStorage) InsertCameraDailyCrossCounts(data []*models.CameraDailyCrossCount) error {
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

func (m *mockTenantStorage) GetCameraDailyCrossCountsInRange(camera *models.Camera, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]models.CameraDailyCrossCount, error) {
	var res []models.CameraDailyCrossCount
	byCamera := m.existingCounts[camera.ID]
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
	id1, _ := os.LookupEnv("TEST_P2P_ID_1")
	username1, _ := os.LookupEnv("TEST_USERNAME_1")
	password1, _ := os.LookupEnv("TEST_PASSWORD_1")
	port1, _ := os.LookupEnv("TEST_PORT_1")

	port1IntValue, _ := strconv.Atoi(port1)

	startDate := civil.Date{Year: 2024, Month: 1, Day: 1}
	endDate := civil.Date{Year: 2025, Month: 1, Day: 1}
	mockStore := NewMockTenantStorage()
	mockSecretsStore := NewMockTenantSecretsStorage()
	mockSecretsStore.SetCameraCredentials(id1, username1, password1)
	activityManager := NewActivityManager(mockStore, mockSecretsStore)
	deviceCommunicator := &rssdkwrapper.SDKWrapper{}
	testCameraId := uint(1)
	deviceCommunicator.Init()
	camera := &models.Camera{
		ID:               testCameraId,
		P2pId:            id1,
		Port:             port1IntValue,
		OemType:          "default",
		Protocol:         "https",
		DdnsIdServerAddr: "",
		P2pType:          "tutk",
	}
	ctx := context.Background()
	cameraHandler, err := cameraactivity.NewCameraActivityClient(ctx, camera, deviceCommunicator)
	if err != nil {
		t.Fatalf("could not create a new camera activity client: %v", err)
	}
	defer cameraHandler.DestroyDevice(ctx)
	activityManager.FetchMissingCCActivity(ctx, cameraHandler, startDate, endDate, models.DetectionTypePerson)

	byCamera := mockStore.existingCounts[testCameraId]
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
	camera models.Camera
	failOn civil.Date
	failed bool
}

func (m *mockHandler) GetCameraModel() models.Camera                                { return m.camera }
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

	mockStore := NewMockTenantStorage()
	mockSecretsStore := NewMockTenantSecretsStorage()
	cam := models.Camera{ID: 1, P2pId: "p2p", Port: 0}
	mockSecretsStore.SetCameraCredentials(cam.P2pId, "u", "p")
	am := NewActivityManager(mockStore, mockSecretsStore)

	mh := &mockHandler{camera: cam, failOn: civil.Date{Year: 2025, Month: 9, Day: 7}}

	ctx := context.Background()
	if err := am.FetchMissingCCActivity(ctx, mh, startDate, endDate, models.DetectionTypePerson); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	byCamera := mockStore.existingCounts[cam.ID]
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
