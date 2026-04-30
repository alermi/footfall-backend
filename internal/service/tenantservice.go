package service

import (
	"context"
	"errors"
	"fmt"
	"go-listen/internal/compensator"
	"go-listen/internal/models"
	"go-listen/internal/storage"
	"log/slog"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"
)

type TenantServiceFactory struct {
	tenantRepository     *storage.TenantRepository
	tenantStore          *storage.TenantStore
	tenantSecretsFactory storage.TenantSecretsFactory
	activityFetcher      ActivityFetcher
}

func NewTenantServiceFactory(
	tenantRepository *storage.TenantRepository,
	tenantStore *storage.TenantStore,
	tenantSecretsFactory storage.TenantSecretsFactory,
	activityFetcher ActivityFetcher,
) *TenantServiceFactory {
	return &TenantServiceFactory{
		tenantRepository:     tenantRepository,
		tenantStore:          tenantStore,
		tenantSecretsFactory: tenantSecretsFactory,
		activityFetcher:      activityFetcher,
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
		activityFetcher:       s.activityFetcher,
		cameraActivityService: cameraActivityService,
	}, nil
}

type TenantService struct {
	tenantID              uuid.UUID
	tenantRepository      *storage.TenantRepository
	tenantStore           *storage.TenantStore
	tenantSecrets         storage.TenantSecrets
	activityFetcher       ActivityFetcher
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

func (ts *TenantService) GetAllCameras(ctx context.Context) ([]models.Camera, error) {
	var cameras []models.Camera

	if err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		var err error
		cameras, err = ts.tenantRepository.GetAllCameras(tx)
		return err
	}); err != nil {
		return nil, err
	}

	return cameras, nil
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

func (ts *TenantService) CreateCamera(ctx context.Context, credentials models.CameraCredentials, config models.CameraConnectionConfig, groupingID uint) error {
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
func (ts *TenantService) CheckCameraConnection(ctx context.Context, credentials models.CameraCredentials, config models.CameraConnectionConfig) error {
	//TODO: Test what happens when this is called as the communicator is being used or two requets at the same time
	return ts.activityFetcher.CheckCameraConnection(ctx, credentials, config)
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

func (am *TenantService) BuildUniformActivityFetchParams(cameras []models.Camera, startDate civil.Date, endDate civil.Date, detectionTypes []models.DetectionType, crossTypes []models.CrossType) (ActivityFetchParams, error) {
	return am.cameraActivityService.BuildUniformActivityFetchParams(cameras, startDate, endDate, detectionTypes, crossTypes)
}

func (ts *TenantService) FillMissingCameraCCActivity(ctx context.Context, fetchRequest ActivityFetchParams) error {
	if len(fetchRequest.CameraFetchCriterias) == 0 {
		return nil
	}
	return ts.cameraActivityService.FillMissingCCActivity(ctx, fetchRequest, ts.activityFetcher, calculateIsFinalized)
}

// TODO: Probably switch to errgroup
func (ts *TenantService) FetchAllMissingCCData(ctx context.Context) error {
	//TODO: Change these date ranges
	startDate := civil.DateOf(time.Now()).AddDays(-7)
	endDate := civil.DateOf(time.Now()).AddDays(1)

	cameras, err := ts.GetAllCameras(ctx)
	if err != nil {
		return fmt.Errorf("error while fetching camera groupings: %w", err)
	}

	fetchRequest, err := ts.cameraActivityService.BuildUniformActivityFetchParams(cameras, startDate, endDate, models.AllDetectionTypes, models.AllCrossTypes)
	if err != nil {
		return fmt.Errorf("error while building uniform activity fetch params: %w", err)
	}
	return ts.FillMissingCameraCCActivity(ctx, fetchRequest)
}
