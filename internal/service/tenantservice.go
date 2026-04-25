package service

import (
	"context"
	"errors"
	"fmt"
	"go-listen/internal/cameraclient"
	"go-listen/internal/compensator"
	"go-listen/internal/models"
	"go-listen/internal/storage"
	"log/slog"
	"sync"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"
)

type TenantServiceFactory struct {
	tenantRepository     *storage.TenantRepository
	tenantStore          *storage.TenantStore
	tenantSecretsFactory storage.TenantSecretsFactory
	deviceCommunicator   cameraclient.DeviceCommunicator
}

func NewTenantServiceFactory(
	tenantRepository *storage.TenantRepository,
	tenantStore *storage.TenantStore,
	tenantSecretsFactory storage.TenantSecretsFactory,
	deviceCommunicator cameraclient.DeviceCommunicator,
) *TenantServiceFactory {
	return &TenantServiceFactory{
		tenantRepository:     tenantRepository,
		tenantStore:          tenantStore,
		tenantSecretsFactory: tenantSecretsFactory,
		deviceCommunicator:   deviceCommunicator,
	}
}

func (s *TenantServiceFactory) ForTenant(tenantID uuid.UUID) (*TenantService, error) {
	if tenantID == uuid.Nil {
		return nil, errors.New("tenantID is nil")
	}
	tenantSecrets, err := s.tenantSecretsFactory.ForTenant(tenantID)
	if err != nil {
		return nil, fmt.Errorf("failed to create a tenant secrets struct: %w", err)
	}
	cameraActivityService := NewCameraActivityService(tenantID, s.tenantStore, s.tenantRepository, tenantSecrets)
	return &TenantService{
		tenantID:              tenantID,
		tenantRepository:      s.tenantRepository,
		tenantStore:           s.tenantStore,
		tenantSecrets:         tenantSecrets,
		deviceCommunicator:    s.deviceCommunicator,
		cameraActivityService: cameraActivityService,
	}, nil
}

type TenantService struct {
	tenantID              uuid.UUID
	tenantRepository      *storage.TenantRepository
	tenantStore           *storage.TenantStore
	tenantSecrets         storage.TenantSecrets
	deviceCommunicator    cameraclient.DeviceCommunicator
	cameraActivityService *CameraActivityService
}

func (ts *TenantService) GetAllCameraGroups(ctx context.Context) ([]models.CameraGrouping, error) {
	var groupings []models.CameraGrouping

	if err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		var err error
		groupings, err = ts.tenantRepository.GetAllCameraGroups(tx)
		return err
	}); err != nil {
		return nil, err
	}

	return groupings, nil
}

func (ts *TenantService) GetAllCameraDailyCrossCountsInRange(ctx context.Context, queryStartDate civil.Date, queryEndDate civil.Date) ([]models.CameraDailyCrossCount, error) {
	var crossCounts []models.CameraDailyCrossCount

	if err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		var err error
		crossCounts, err = ts.tenantRepository.GetAllCameraDailyCrossCountsInRange(tx, queryStartDate, queryEndDate)
		return err
	}); err != nil {
		return nil, err
	}

	return crossCounts, nil
}

func (ts *TenantService) GetAllCameraGroupDailyCrossCountsInRange(ctx context.Context, groupingID uint, queryStartDate civil.Date, queryEndDate civil.Date) ([]models.CameraDailyCrossCount, error) {
	var crossCounts []models.CameraDailyCrossCount
	if err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		var err error
		crossCounts, err = ts.tenantRepository.GetAllCameraGroupDailyCrossCountsInRange(tx, groupingID, queryStartDate, queryEndDate)
		return err
	}); err != nil {
		return nil, err
	}
	return crossCounts, nil
}

func (ts *TenantService) GetCameraDailyCrossCountsInRange(ctx context.Context, cameraID uint, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]models.CameraDailyCrossCount, error) {
	return ts.cameraActivityService.GetCameraDailyCrossCountsInRange(ctx, cameraID, startDate, endDate, crossType, detectionType)
}

func (ts *TenantService) CreateCameraGrouping(ctx context.Context, name string) (*models.CameraGrouping, error) {
	var cameraGrouping *models.CameraGrouping
	err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		cameraGrouping = &models.CameraGrouping{
			Name: name,
		}
		return ts.tenantRepository.InsertCameraGrouping(tx, cameraGrouping)
	})
	if err != nil {
		return nil, err
	}
	return cameraGrouping, nil
}

type CameraCredentials struct {
	Username string
	Password string
}

func (ts *TenantService) CreateCamera(ctx context.Context, credentials CameraCredentials, config models.CameraConnectionConfig, groupingID uint) error {
	comp := compensator.NewCompensator(2)
	defer func() {
		if err := comp.ExecuteRollbacks(ctx); err != nil {
			slog.Error("Error executing rollbacks", "error", err)
		}
	}()
	camera := &models.Camera{
		CameraConnectionConfig: config,
		CameraGroupingId:       groupingID,
	}

	err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		return ts.tenantRepository.InsertCamera(tx, camera)
	})

	if err != nil {
		slog.Error("Error inserting camera", "error", err)
		return err
	}

	comp.AddRollback(func(rollbackCtx context.Context) error {
		return ts.tenantStore.WithTenantTx(rollbackCtx, ts.tenantID, func(tx storage.TenantTx) error {
			return ts.tenantRepository.DeleteCamera(tx, camera.ID)
		})
	})
	//TODO: Probably insert or OVERWRITE the credentials if it already exists
	err = ts.tenantSecrets.StoreCameraCredentials(config.P2pId, credentials.Username, credentials.Password)
	if err != nil {
		slog.Error("Error storing camera credentials", "error", err)
		return err
	}
	comp.AddRollback(func(rollbackCtx context.Context) error {
		//TODO: Make this take in a context
		return ts.tenantSecrets.DeleteCameraCredentials(config.P2pId)
	})

	comp.SetSuccess()
	return nil
}

// TODO: Change this. This will definitely cause issues if the scheduled task starts running between this and the initialize call or another call gets made
func (ts *TenantService) CheckCameraConnection(ctx context.Context, credentials CameraCredentials, config models.CameraConnectionConfig) error {
	//TODO: Test what happens when this is called as the communicator is being used or two requets at the same time
	cameraClient, err := cameraclient.NewCameraClient(ctx, config, ts.deviceCommunicator)
	if err != nil {
		return fmt.Errorf("error while creating a new camera client: %w", err)
	}
	defer func() {
		if err := cameraClient.DestroyDevice(ctx); err != nil {
			slog.Error("Error on camera destroy", "error", err)
		}
	}()
	err = cameraClient.Connect(ctx, credentials.Username, credentials.Password)
	if err != nil {
		slog.Error("Error on camera connect", "error", err)
		return err
	}
	defer func() {
		if err := cameraClient.Disconnect(ctx); err != nil {
			slog.Error("Error on camera disconnect", "error", err)
		}
	}()
	slog.Info("Camera connection successful")
	return nil
}

func (ts *TenantService) GetCameraById(ctx context.Context, cameraID uint) (*models.Camera, error) {
	var camera *models.Camera
	if err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		var err error
		camera, err = ts.tenantRepository.GetCameraById(tx, cameraID)
		return err
	}); err != nil {
		return nil, err
	}
	return camera, nil
}

// TODO: Improve this function to be dependent on the camera's actual time
// Currently, this is a crude function that returns finalized if the activity date is 2 days before the server time
func calculateIsFinalized(activityDate civil.Date) bool {
	serverTime := time.Now()
	serverCivilDate := civil.DateOf(serverTime)

	daysSinceActivity := serverCivilDate.DaysSince(activityDate)
	return daysSinceActivity >= 2
}

func (ts *TenantService) FillMissingCameraCCActivity(ctx context.Context, fetchRequest FetchRequest) error {
	if len(fetchRequest.FetchConfigs) == 0 {
		return nil
	}

	camera, err := ts.GetCameraById(ctx, fetchRequest.CameraID)
	if err != nil {
		return err
	}
	cameraClient, err := cameraclient.NewCameraClient(ctx, camera.CameraConnectionConfig, ts.deviceCommunicator)
	if err != nil {
		return err
	}
	defer func() {
		if err := cameraClient.DestroyDevice(ctx); err != nil {
			slog.Error("Error on camera destroy", "error", err)
		}
	}()
	return ts.cameraActivityService.FillMissingCCActivity(ctx, cameraClient, fetchRequest, calculateIsFinalized)
}

// TODO: Probably switch to errgroup
func (ts *TenantService) FetchAllMissingCCData(ctx context.Context) error {
	//TODO: Change these date ranges
	startDate := civil.DateOf(time.Now()).AddDays(-7)
	endDate := civil.DateOf(time.Now()).AddDays(1)

	cameraGroups, err := ts.GetAllCameraGroups(ctx)
	if err != nil {
		return fmt.Errorf("error while fetching camera groupings: %w", err)
	}

	var accumulatedErrors []error
	var errorsMutex sync.Mutex

	var wg sync.WaitGroup

	for _, currCameraGroup := range cameraGroups {
		for _, currCamera := range currCameraGroup.Cameras {
			wg.Add(1)
			go func(ctx context.Context, cameraID uint, startDate civil.Date, endDate civil.Date) {
				defer wg.Done()

				fetchRequest := buildGenericFetchRequest(cameraID, startDate, endDate)
				fetchError := ts.FillMissingCameraCCActivity(ctx, fetchRequest)
				if fetchError != nil {
					errorsMutex.Lock()
					accumulatedErrors = append(accumulatedErrors, fetchError)
					errorsMutex.Unlock()
				}
			}(ctx, currCamera.ID, startDate, endDate)
		}
	}
	wg.Wait()

	return errors.Join(accumulatedErrors...)
}

func buildGenericFetchRequest(cameraID uint, startDate civil.Date, endDate civil.Date) FetchRequest {
	fetchConfigs := make([]FetchConfig, len(models.AllDetectionTypes)*len(models.AllCrossTypes))
	for i, currDetectionType := range models.AllDetectionTypes {
		for j, currCrossType := range models.AllCrossTypes {
			index := i*len(models.AllCrossTypes) + j
			fetchConfigs[index] = FetchConfig{
				StartDate:     startDate,
				EndDate:       endDate,
				DetectionType: currDetectionType,
				CrossType:     currCrossType,
			}
		}
	}
	return FetchRequest{
		CameraID:     cameraID,
		FetchConfigs: fetchConfigs,
	}
}
