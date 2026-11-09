package service

import (
	"context"
	"errors"
	"fmt"
	"github.com/alermi/footfall-backend/internal/cameraproxy"
	"github.com/alermi/footfall-backend/internal/camerastatus"
	"github.com/alermi/footfall-backend/internal/compensator"
	"github.com/alermi/footfall-backend/internal/models"
	"github.com/alermi/footfall-backend/internal/storage"
	"log/slog"
	"slices"
	"sync"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"
)

type TenantServiceFactory struct {
	tenantRepository             tenantRepository
	tenantStore                  tenantStore
	tenantSecretsFactory         storage.TenantSecretsFactory
	activityFetcher              ActivityFetcher
	cameraStatusMapProvider      CameraStatusMapProvider
	tenantCameraStatusMaps       map[uuid.UUID]*camerastatus.CameraStatusMap //TODO: Clear elements from this map when a tenant is deleted
	tenantCameraStatusMapsMutex  sync.Mutex
	cameraActivityServiceFactory *CameraActivityServiceFactory
}

type CameraStatusMapProvider = func() *camerastatus.CameraStatusMap

func NewTenantServiceFactory(
	tenantRepository tenantRepository,
	tenantStore tenantStore,
	tenantSecretsFactory storage.TenantSecretsFactory,
	activityFetcher ActivityFetcher,
	cameraStatusMapProvider CameraStatusMapProvider,
	cameraActivityServiceFactory *CameraActivityServiceFactory,
) *TenantServiceFactory {
	return &TenantServiceFactory{
		tenantRepository:             tenantRepository,
		tenantStore:                  tenantStore,
		tenantSecretsFactory:         tenantSecretsFactory,
		activityFetcher:              activityFetcher,
		cameraStatusMapProvider:      cameraStatusMapProvider,
		tenantCameraStatusMaps:       map[uuid.UUID]*camerastatus.CameraStatusMap{},
		tenantCameraStatusMapsMutex:  sync.Mutex{},
		cameraActivityServiceFactory: cameraActivityServiceFactory,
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
	s.tenantCameraStatusMapsMutex.Lock()
	statusMap, ok := s.tenantCameraStatusMaps[tenantID]
	if !ok {
		s.tenantCameraStatusMaps[tenantID] = s.cameraStatusMapProvider()
		statusMap = s.tenantCameraStatusMaps[tenantID]
	}
	s.tenantCameraStatusMapsMutex.Unlock()

	cameraActivityService, err := s.cameraActivityServiceFactory.ForTenant(tenantID)
	if err != nil {
		return nil, fmt.Errorf("error while creating camera activity service while building tenant service: %w", err)
	}
	return &TenantService{
		tenantID:              tenantID,
		tenantRepository:      s.tenantRepository,
		tenantStore:           s.tenantStore,
		tenantSecrets:         tenantSecrets,
		activityFetcher:       s.activityFetcher,
		cameraActivityService: cameraActivityService,
		cameraStatusMap:       statusMap,
	}, nil
}

type tenantRepository interface {
	GetAllCameraGroups(tx storage.TenantTx) ([]models.CameraGrouping, error)
	GetAllCameras(tx storage.TenantTx) ([]models.Camera, error)
	GetAllCamerasIncludingGroupings(tx storage.TenantTx) ([]models.Camera, error)
	GetAllCameraGroupDailyCrossCountsInRange(tx storage.TenantTx, groupingID uint, startDate civil.Date, endDate civil.Date) ([]models.CameraDailyCrossCount, error)
	InsertCameraGrouping(tx storage.TenantTx, cameraGrouping *models.CameraGrouping) error
	InsertCamera(tx storage.TenantTx, camera *models.Camera) error
	ModifyCamera(tx storage.TenantTx, cameraID uint, modifyRequest storage.ModifyCameraRepositoryRequest) error
	DeleteCamera(tx storage.TenantTx, cameraID uint) error
	GetCameraById(tx storage.TenantTx, cameraId uint) (*models.Camera, error)
	GetCameraByIdIncludingGroupings(tx storage.TenantTx, cameraID uint) (*models.Camera, error)
	AddCameraToGrouping(tx storage.TenantTx, cameraID uint, cameraGroupingID uint) error
}

type cameraActivityService interface {
	FetchMissingActivity(ctx context.Context, fetchRequest ActivityFetchParams, activityFetcher ActivityFetcher) (cameraproxy.FetchOutput, error)
	StoreFetchedActivity(ctx context.Context, activities []cameraproxy.ActivityFetchResult, dataFinalizer func(civil.Date) bool) error
}
type TenantService struct {
	tenantID              uuid.UUID
	tenantRepository      tenantRepository
	tenantStore           tenantStore
	tenantSecrets         storage.TenantSecrets
	activityFetcher       ActivityFetcher
	cameraActivityService cameraActivityService
	cameraStatusMap       *camerastatus.CameraStatusMap
}

func (ts *TenantService) Initialize(ctx context.Context) error {
	cameras, err := ts.GetAllCameras(ctx)
	if err != nil {
		return fmt.Errorf("failed to initialize tenant service: %w", err)
	}
	for _, camera := range cameras {
		ts.cameraStatusMap.Set(camera.ID, camerastatus.StatusUnknown)
	}
	return nil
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

func (ts *TenantService) GetAllCamerasIncludingGroupings(ctx context.Context) ([]models.Camera, error) {
	var cameras []models.Camera

	if err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		var err error
		cameras, err = ts.tenantRepository.GetAllCamerasIncludingGroupings(tx)
		return err
	}); err != nil {
		return nil, err
	}

	return cameras, nil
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

// func (ts *TenantService) GetCameraDailyCrossCountsInRange(ctx context.Context, cameraID uint, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]models.CameraDailyCrossCount, error) {
// 	return ts.cameraActivityService.GetCameraDailyCrossCountsInRange(ctx, cameraID, startDate, endDate, crossType, detectionType)
// }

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

func (ts *TenantService) CreateCamera(ctx context.Context, credentials models.CameraCredentials, config models.CameraConnectionConfig, groupingIDs []uint) (*models.Camera, error) {
	comp := compensator.NewCompensator(3)
	defer func() {
		if err := comp.ExecuteRollbacks(ctx); err != nil {
			slog.Error("Error executing rollbacks", "error", err)
		}
	}()
	camera := &models.Camera{
		CameraConnectionConfig: config,
	}

	// A repeated ID would violate the join table's primary key, and asking for the same grouping
	// twice still means one membership.
	groupingIDs = slices.Clone(groupingIDs)
	slices.Sort(groupingIDs)
	groupingIDs = slices.Compact(groupingIDs)

	var createdCamera *models.Camera
	err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		if err := ts.tenantRepository.InsertCamera(tx, camera); err != nil {
			return fmt.Errorf(`could not insert camera: %w`, err)
		}
		for _, groupingID := range groupingIDs {
			if err := ts.tenantRepository.AddCameraToGrouping(tx, camera.ID, groupingID); err != nil {
				return fmt.Errorf(`could not create camera to camera grouping connection: %w`, err)
			}
		}
		// Read back because inserting the links doesn't load the groupings, and callers get the
		// camera the way GetAllCamerasIncludingGroupings lists it.
		var err error
		createdCamera, err = ts.tenantRepository.GetCameraByIdIncludingGroupings(tx, camera.ID)
		if err != nil {
			return fmt.Errorf(`could not read back the created camera: %w`, err)
		}
		return nil
	})
	if err != nil {
		slog.Error("Error inserting camera", "error", err)
		return nil, err
	}

	comp.AddRollback(func(rollbackCtx context.Context) error {
		return ts.tenantStore.WithTenantTx(rollbackCtx, ts.tenantID, func(tx storage.TenantTx) error {
			return ts.tenantRepository.DeleteCamera(tx, camera.ID)
		})
	})

	ts.cameraStatusMap.Set(camera.ID, camerastatus.StatusUnknown) //TODO: Delete elements from this map when a camera is deleted
	comp.AddRollback(func(rollbackCtx context.Context) error {
		ts.cameraStatusMap.Remove(camera.ID)
		return nil
	})

	//TODO: Probably insert or OVERWRITE the credentials if it already exists
	err = ts.tenantSecrets.StoreCameraCredentials(config.P2pId, credentials)
	if err != nil {
		slog.Error("Error storing camera credentials", "error", err)
		return nil, err
	}
	comp.AddRollback(func(rollbackCtx context.Context) error {
		//TODO: Make this take in a context
		return ts.tenantSecrets.DeleteCameraCredentials(config.P2pId)
	})

	comp.SetSuccess()
	return createdCamera, nil
}

type ModifyCameraRequest struct {
	Record      *storage.ModifyCameraRepositoryRequest
	Credentials *models.CameraCredentials
}

// TODO: Currently this can overwrite valid changes on rollback as a race condition. Fix this in the future.
func (ts *TenantService) ModifyCamera(ctx context.Context, cameraID uint, modifyCameraReq ModifyCameraRequest) error {
	comp := compensator.NewCompensator(2)
	defer func() {
		if err := comp.ExecuteRollbacks(ctx); err != nil {
			slog.Error("Error executing rollbacks", "error", err)
		}
	}()

	originalCamera, err := ts.GetCameraById(ctx, cameraID)
	if err != nil {
		return fmt.Errorf("error getting camera while modifying: %w", err)
	}

	if modifyCameraReq.Record != nil {
		if err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
			return ts.tenantRepository.ModifyCamera(tx, cameraID, *modifyCameraReq.Record)
		}); err != nil {
			return fmt.Errorf("error while modifying camera record: %w", err)
		}

		comp.AddRollback(func(rollbackCtx context.Context) error {
			return ts.tenantStore.WithTenantTx(rollbackCtx, ts.tenantID, func(tx storage.TenantTx) error {
				return ts.tenantRepository.ModifyCamera(tx, cameraID, storage.ModifyCameraRepositoryRequest{
					Port:             &originalCamera.Port,
					DdnsIDServerAddr: &originalCamera.DdnsIdServerAddr,
					P2PType:          &originalCamera.P2pType,
					OemType:          &originalCamera.OemType,
					Protocol:         &originalCamera.Protocol,
				})
			})
		})
	}

	if modifyCameraReq.Credentials != nil {
		originalCredentials, err := ts.tenantSecrets.GetCameraCredentials(originalCamera.P2pId)
		if err != nil {
			return fmt.Errorf("error getting camera credentials while modifying: %w", err)
		}

		if err = ts.tenantSecrets.UpdateCameraCredentials(originalCamera.P2pId, *modifyCameraReq.Credentials); err != nil {
			return fmt.Errorf("error while modifying camera credentials: %w", err)
		}

		comp.AddRollback(func(rollbackCtx context.Context) error {
			return ts.tenantSecrets.UpdateCameraCredentials(originalCamera.P2pId, originalCredentials)
		})

	}
	comp.SetSuccess()
	return nil
}
func (ts *TenantService) RemoveCamera(ctx context.Context, cameraID uint) error {
	comp := compensator.NewCompensator(2)
	defer func() {
		if err := comp.ExecuteRollbacks(ctx); err != nil {
			slog.Error("Error executing rollbacks", "error", err)
		}
	}()

	camera, err := ts.GetCameraById(ctx, cameraID)
	if err != nil {
		return fmt.Errorf("error getting camera while removing: %w", err)
	}

	credentials, err := ts.tenantSecrets.GetCameraCredentials(camera.P2pId)
	if err != nil {
		return fmt.Errorf("error getting camera credentials while removing: %w", err)
	}

	if err := ts.tenantSecrets.DeleteCameraCredentials(camera.P2pId); err != nil {
		return fmt.Errorf("error while removing camera credentials: %w", err)
	}

	comp.AddRollback(func(ctx context.Context) error {
		return ts.tenantSecrets.StoreCameraCredentials(camera.P2pId, credentials)
	})

	if err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		return ts.tenantRepository.DeleteCamera(tx, cameraID)
	}); err != nil {
		return fmt.Errorf("error while deleting camera record: %w", err)
	}
	comp.AddRollback(func(ctx context.Context) error {
		return nil // TODO: Will require handling the camera activity cascade delete
	})

	ts.cameraStatusMap.Remove(cameraID)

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

func (ts *TenantService) FillMissingCameraCCActivity(ctx context.Context, fetchRequest ActivityFetchParams) error {
	if len(fetchRequest.CameraFetchCriterias) == 0 {
		return nil
	}
	fetchOutput, err := ts.cameraActivityService.FetchMissingActivity(ctx, fetchRequest, ts.activityFetcher)
	if err != nil {
		return fmt.Errorf("could not fetch camera activity while filling missing data: %w", err)
	}

	ts.processCameraFetchSummaries(fetchOutput.CameraSummaries)
	if err := ts.cameraActivityService.StoreFetchedActivity(ctx, fetchOutput.ActivityFetchResults, calculateIsFinalized); err != nil {
		return fmt.Errorf("could not store fetched camera activity while filling missing data: %w", err)
	}
	return nil
}

func (ts *TenantService) processCameraFetchSummaries(summaries []cameraproxy.CameraSummary) {
	for _, cameraSummary := range summaries {
		slog.Info("Camera fetch summary",
			"camera_id", cameraSummary.CameraID,
			"p2p_id", cameraSummary.P2pID,
			"successful_fetches", cameraSummary.SuccessfulFetches,
			"connection_error", cameraSummary.ConnectionError,
			"fetch_errors_count", len(cameraSummary.FetchErrors),
		)

		if cameraSummary.ConnectionError != "" {
			ts.cameraStatusMap.Set(cameraSummary.CameraID, camerastatus.StatusDisconnected)
			continue
		}
		if len(cameraSummary.FetchErrors) > 0 && cameraSummary.SuccessfulFetches == 0 {
			ts.cameraStatusMap.Set(cameraSummary.CameraID, camerastatus.StatusFetchError)
			continue
		}

		ts.cameraStatusMap.Set(cameraSummary.CameraID, camerastatus.StatusConnected)

	}
}

// TODO: Probably switch to errgroup
func (ts *TenantService) FetchAllMissingCCData(ctx context.Context) error {
	//TODO: Change these date ranges
	startDate := civil.DateOf(time.Now()).AddDays(-7)
	endDate := civil.DateOf(time.Now()).AddDays(1)

	cameras, err := ts.GetAllCameras(ctx)
	if err != nil {
		return fmt.Errorf("error while fetching cameras: %w", err)
	}

	fetchRequest, err := ts.BuildUniformActivityFetchParams(cameras, startDate, endDate, models.AllDetectionTypes, models.AllCrossTypes)
	if err != nil {
		return fmt.Errorf("error while building uniform activity fetch params: %w", err)
	}
	return ts.FillMissingCameraCCActivity(ctx, fetchRequest)
}

func (ts *TenantService) GetAllCamerasStatus() map[uint]camerastatus.CameraStatus {
	return ts.cameraStatusMap.GetAll()
}

func (ts *TenantService) BuildUniformActivityFetchParams(
	cameras []models.Camera,
	startDate civil.Date,
	endDate civil.Date,
	detectionTypes []models.DetectionType,
	crossTypes []models.CrossType) (ActivityFetchParams, error) {
	cameraFetchCriterias := make([]CameraFetchCriteria, 0, len(cameras))
	for _, camera := range cameras {
		fetchCriterias := make([]FetchCriteria, 0, len(detectionTypes)*len(crossTypes))

		for _, detectionType := range detectionTypes {
			for _, crossType := range crossTypes {
				fetchCriterias = append(fetchCriterias, FetchCriteria{
					StartDate:     startDate,
					EndDate:       endDate,
					DetectionType: detectionType,
					CrossType:     crossType,
				})
			}
		}
		credentials, err := ts.tenantSecrets.GetCameraCredentials(camera.P2pId)
		if err != nil {
			return ActivityFetchParams{}, fmt.Errorf("error getting camera credentials for camera %d (p2p_id: %s): %w", camera.ID, camera.P2pId, err)
		}
		cameraFetchCriterias = append(cameraFetchCriterias, CameraFetchCriteria{
			CameraID:         camera.ID,
			Username:         credentials.Username,
			Password:         credentials.Password,
			ConnectionConfig: camera.CameraConnectionConfig,
			FetchCriterias:   fetchCriterias,
		})
	}

	return ActivityFetchParams{
		CameraFetchCriterias: cameraFetchCriterias,
	}, nil
}
