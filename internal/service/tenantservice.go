package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"

	"github.com/alermi/footfall-backend/internal/cameraproxy"
	"github.com/alermi/footfall-backend/internal/camerastatus"
	"github.com/alermi/footfall-backend/internal/compensator"
	"github.com/alermi/footfall-backend/internal/models"
	"github.com/alermi/footfall-backend/internal/storage"
)

type TenantServiceFactory struct {
	tenantRepository             tenantRepository
	tenantStore                  tenantStore
	tenantSecretsFactory         storage.TenantSecretsFactory
	activityFetcher              ActivityFetcher
	cameraStatusMapProvider      CameraStatusMapProvider
	tenantCameraStatusMaps       map[uuid.UUID]*camerastatus.Map //TODO: Clear elements from this map when a tenant is deleted
	tenantCameraStatusMapsMutex  sync.Mutex
	cameraActivityServiceFactory *CameraActivityServiceFactory
}

type CameraStatusMapProvider = func() *camerastatus.Map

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
		tenantCameraStatusMaps:       map[uuid.UUID]*camerastatus.Map{},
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
	CameraGroups(tx storage.TenantTx) ([]models.CameraGrouping, error)
	Cameras(tx storage.TenantTx) ([]models.Camera, error)
	CamerasIncludingGroupings(tx storage.TenantTx) ([]models.Camera, error)
	CameraGroupDailyCrossCountsInRange(tx storage.TenantTx, groupingID uint, startDate civil.Date, endDate civil.Date) ([]models.CameraDailyCrossCount, error)
	InsertCameraGrouping(tx storage.TenantTx, cameraGrouping *models.CameraGrouping) error
	RenameCameraGrouping(tx storage.TenantTx, cameraGroupingID uint, name string) error
	InsertCamera(tx storage.TenantTx, camera *models.Camera) error
	ModifyCamera(tx storage.TenantTx, cameraID uint, modifyRequest storage.ModifyCameraRepositoryRequest) error
	DeleteCamera(tx storage.TenantTx, cameraID uint) error
	DeleteCameraGrouping(tx storage.TenantTx, cameraGroupingID uint) error
	CameraByID(tx storage.TenantTx, cameraID uint) (*models.Camera, error)
	CameraByIDIncludingGroupingsForUpdate(tx storage.TenantTx, cameraID uint) (*models.Camera, error)
	CameraByIDIncludingGroupings(tx storage.TenantTx, cameraID uint) (*models.Camera, error)
	SetCameraGroupings(tx storage.TenantTx, cameraID uint, groupingIDs []uint) error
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
	cameraStatusMap       *camerastatus.Map
}

func (ts *TenantService) Initialize(ctx context.Context) error {
	cameras, err := ts.Cameras(ctx)
	if err != nil {
		return fmt.Errorf("failed to initialize tenant service: %w", err)
	}
	for _, camera := range cameras {
		ts.cameraStatusMap.Set(camera.ID, camerastatus.StatusUnknown)
	}
	return nil
}

func (ts *TenantService) CameraGroups(ctx context.Context) ([]models.CameraGrouping, error) {
	var groupings []models.CameraGrouping

	if err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		var err error
		groupings, err = ts.tenantRepository.CameraGroups(tx)
		return err
	}); err != nil {
		return nil, err
	}

	return groupings, nil
}

func (ts *TenantService) Cameras(ctx context.Context) ([]models.Camera, error) {
	var cameras []models.Camera

	if err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		var err error
		cameras, err = ts.tenantRepository.Cameras(tx)
		return err
	}); err != nil {
		return nil, err
	}

	return cameras, nil
}

func (ts *TenantService) CamerasIncludingGroupings(ctx context.Context) ([]models.Camera, error) {
	var cameras []models.Camera

	if err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		var err error
		cameras, err = ts.tenantRepository.CamerasIncludingGroupings(tx)
		return err
	}); err != nil {
		return nil, err
	}

	return cameras, nil
}

func (ts *TenantService) CameraGroupDailyCrossCountsInRange(ctx context.Context, groupingID uint, queryStartDate civil.Date, queryEndDate civil.Date) ([]models.CameraDailyCrossCount, error) {
	var crossCounts []models.CameraDailyCrossCount
	if err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		var err error
		crossCounts, err = ts.tenantRepository.CameraGroupDailyCrossCountsInRange(tx, groupingID, queryStartDate, queryEndDate)
		return err
	}); err != nil {
		return nil, err
	}
	return crossCounts, nil
}

// func (ts *TenantService) CameraDailyCrossCountsInRange(ctx context.Context, cameraID uint, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]models.CameraDailyCrossCount, error) {
// 	return ts.cameraActivityService.CameraDailyCrossCountsInRange(ctx, cameraID, startDate, endDate, crossType, detectionType)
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

func (ts *TenantService) RenameCameraGrouping(ctx context.Context, cameraGroupingID uint, name string) error {
	return ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		return ts.tenantRepository.RenameCameraGrouping(tx, cameraGroupingID, name)
	})
}

func (ts *TenantService) CreateRaySharpCamera(ctx context.Context, credentials models.CameraCredentials, details models.RaySharpDetails, groupingIDs []uint) (*models.Camera, error) {
	comp := compensator.New(3)
	defer func() {
		if err := comp.ExecuteRollbacks(ctx); err != nil {
			slog.Error("Error executing rollbacks", "error", err)
		}
	}()

	camera, err := ts.insertCamera(ctx, &models.Camera{
		Type:     models.CameraTypeRaySharp,
		RaySharp: &details,
	}, groupingIDs)
	if err != nil {
		return nil, err
	}

	comp.AddRollback(func(rollbackCtx context.Context) error {
		return ts.tenantStore.WithTenantTx(rollbackCtx, ts.tenantID, func(tx storage.TenantTx) error {
			return ts.tenantRepository.DeleteCamera(tx, camera.ID)
		})
	})

	ts.cameraStatusMap.Set(camera.ID, camerastatus.StatusUnknown)
	comp.AddRollback(func(rollbackCtx context.Context) error {
		ts.cameraStatusMap.Remove(camera.ID)
		return nil
	})

	//TODO: Probably insert or OVERWRITE the credentials if it already exists
	err = ts.tenantSecrets.StoreCameraCredentials(details.P2PID, credentials)
	if err != nil {
		slog.Error("Error storing camera credentials", "error", err)
		return nil, err
	}
	comp.AddRollback(func(rollbackCtx context.Context) error {
		//TODO: Make this take in a context
		return ts.tenantSecrets.DeleteCameraCredentials(details.P2PID)
	})

	comp.SetSuccess()
	return camera, nil
}

func (ts *TenantService) CreateDahuaCamera(ctx context.Context, details models.DahuaDetails, groupingIDs []uint) (*models.Camera, error) {
	camera, err := ts.insertCamera(ctx, &models.Camera{
		Type:  models.CameraTypeDahua,
		Dahua: &details,
	}, groupingIDs)
	if err != nil {
		return nil, err
	}

	ts.cameraStatusMap.Set(camera.ID, camerastatus.StatusUnknown)
	return camera, nil
}

func (ts *TenantService) insertCamera(ctx context.Context, camera *models.Camera, groupingIDs []uint) (*models.Camera, error) {
	var createdCamera *models.Camera
	err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		if err := ts.tenantRepository.InsertCamera(tx, camera); err != nil {
			return fmt.Errorf(`could not insert camera: %w`, err)
		}
		if err := ts.tenantRepository.SetCameraGroupings(tx, camera.ID, groupingIDs); err != nil {
			return fmt.Errorf(`could not set camera groupings: %w`, err)
		}
		// Read back because inserting the links doesn't load the groupings, and callers get the
		// camera the way CamerasIncludingGroupings lists it.
		var err error
		createdCamera, err = ts.tenantRepository.CameraByIDIncludingGroupings(tx, camera.ID)
		if err != nil {
			return fmt.Errorf(`could not read back the created camera: %w`, err)
		}
		return nil
	})
	if err != nil {
		slog.Error("Error inserting camera", "error", err)
		return nil, err
	}
	return createdCamera, nil
}

type ModifyCameraRequest struct {
	Record      *storage.ModifyCameraRepositoryRequest
	Credentials *models.CameraCredentials
	// A pointer, because an empty list is a change too: it takes the camera out of every grouping.
	GroupingIDs *[]uint
}

// TODO: Switch optimistic locking from using UpdatedAt to mod count
func (ts *TenantService) ModifyCamera(ctx context.Context, cameraID uint, modifyCameraReq ModifyCameraRequest) error {
	comp := compensator.New(2)
	defer func() {
		if err := comp.ExecuteRollbacks(ctx); err != nil {
			slog.Error("Error executing rollbacks", "error", err)
		}
	}()

	var originalCamera *models.Camera
	var modifiedCamera *models.Camera
	var originalGroupingIDs []uint
	if err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		var err error
		originalCamera, err = ts.tenantRepository.CameraByIDIncludingGroupingsForUpdate(tx, cameraID)
		if err != nil {
			return err
		}
		originalGroupingIDs = make([]uint, 0, len(originalCamera.CameraGroupings))
		for _, grouping := range originalCamera.CameraGroupings {
			originalGroupingIDs = append(originalGroupingIDs, grouping.ID)
		}
		if modifyCameraReq.Record != nil {
			if err := ts.tenantRepository.ModifyCamera(tx, cameraID, *modifyCameraReq.Record); err != nil {
				return err
			}
		}
		if modifyCameraReq.GroupingIDs != nil {
			if err := ts.tenantRepository.SetCameraGroupings(tx, cameraID, *modifyCameraReq.GroupingIDs); err != nil {
				return err
			}
		}

		modifiedCamera, err = ts.tenantRepository.CameraByID(tx, cameraID)
		return err
	}); err != nil {
		return fmt.Errorf("repository error while modifying camera record: %w", err)
	}

	comp.AddRollback(func(rollbackCtx context.Context) error {
		return ts.tenantStore.WithTenantTx(rollbackCtx, ts.tenantID, func(tx storage.TenantTx) error {
			currentCamera, err := ts.tenantRepository.CameraByIDIncludingGroupingsForUpdate(tx, cameraID)
			if err != nil {
				return fmt.Errorf("error getting camera while modifying: %w", err)
			}

			if modifiedCamera.UpdatedAt != currentCamera.UpdatedAt {
				return fmt.Errorf("camera record has changed since the original edit")
			}

			if modifyCameraReq.Record != nil {
				if err := ts.tenantRepository.ModifyCamera(tx, cameraID, storage.ModifyCameraRepositoryRequest{
					Port:             &originalCamera.RaySharp.Port,
					DDNSIDServerAddr: &originalCamera.RaySharp.DDNSIDServerAddr,
					P2PType:          &originalCamera.RaySharp.P2PType,
					OEMType:          &originalCamera.RaySharp.OEMType,
					Protocol:         &originalCamera.RaySharp.Protocol,
				}); err != nil {
					return err
				}
			}
			if modifyCameraReq.GroupingIDs != nil {
				if err := ts.tenantRepository.SetCameraGroupings(tx, cameraID, originalGroupingIDs); err != nil {
					return fmt.Errorf("error while replacing camera groupings: %w", err)
				}
			}
			return nil
		})
	})

	if modifyCameraReq.Credentials != nil {
		originalCredentials, err := ts.tenantSecrets.CameraCredentials(originalCamera.RaySharp.P2PID)
		if err != nil {
			return fmt.Errorf("error getting camera credentials while modifying: %w", err)
		}

		if err = ts.tenantSecrets.UpdateCameraCredentials(originalCamera.RaySharp.P2PID, *modifyCameraReq.Credentials); err != nil {
			return fmt.Errorf("error while modifying camera credentials: %w", err)
		}

		comp.AddRollback(func(rollbackCtx context.Context) error {
			return ts.tenantSecrets.UpdateCameraCredentials(originalCamera.RaySharp.P2PID, originalCredentials)
		})

	}
	comp.SetSuccess()
	return nil
}
func (ts *TenantService) RemoveCamera(ctx context.Context, cameraID uint) error {
	comp := compensator.New(2)
	defer func() {
		if err := comp.ExecuteRollbacks(ctx); err != nil {
			slog.Error("Error executing rollbacks", "error", err)
		}
	}()

	camera, err := ts.CameraByID(ctx, cameraID)
	if err != nil {
		return fmt.Errorf("error getting camera while removing: %w", err)
	}

	// Only RaySharp cameras have credentials.
	if camera.RaySharp != nil {
		credentials, err := ts.tenantSecrets.CameraCredentials(camera.RaySharp.P2PID)
		if err != nil {
			return fmt.Errorf("error getting camera credentials while removing: %w", err)
		}

		if err := ts.tenantSecrets.DeleteCameraCredentials(camera.RaySharp.P2PID); err != nil {
			return fmt.Errorf("error while removing camera credentials: %w", err)
		}

		comp.AddRollback(func(ctx context.Context) error {
			return ts.tenantSecrets.StoreCameraCredentials(camera.RaySharp.P2PID, credentials)
		})
	}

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

func (ts *TenantService) RemoveCameraGrouping(ctx context.Context, cameraGroupingID uint) error {
	return ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		return ts.tenantRepository.DeleteCameraGrouping(tx, cameraGroupingID)
	})
}

func (ts *TenantService) CameraByID(ctx context.Context, cameraID uint) (*models.Camera, error) {
	var camera *models.Camera
	if err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		var err error
		camera, err = ts.tenantRepository.CameraByID(tx, cameraID)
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

// FillMissingCameraCCActivity returns the state each camera's fetch ended in.
func (ts *TenantService) FillMissingCameraCCActivity(ctx context.Context, fetchRequest ActivityFetchParams) (map[uint]camerastatus.State, error) {
	if len(fetchRequest.CameraFetchCriterias) == 0 {
		return nil, nil
	}
	fetchOutput, err := ts.cameraActivityService.FetchMissingActivity(ctx, fetchRequest, ts.activityFetcher)
	if err != nil {
		return nil, fmt.Errorf("could not fetch camera activity while filling missing data: %w", err)
	}

	fetchStates := ts.processCameraFetchSummaries(fetchOutput.CameraSummaries)
	if err := ts.cameraActivityService.StoreFetchedActivity(ctx, fetchOutput.ActivityFetchResults, calculateIsFinalized); err != nil {
		return nil, fmt.Errorf("could not store fetched camera activity while filling missing data: %w", err)
	}
	return fetchStates, nil
}

func (ts *TenantService) processCameraFetchSummaries(summaries []cameraproxy.CameraSummary) map[uint]camerastatus.State {
	fetchStates := make(map[uint]camerastatus.State, len(summaries))
	for _, cameraSummary := range summaries {
		slog.Info("Camera fetch summary",
			"camera_id", cameraSummary.CameraID,
			"p2p_id", cameraSummary.P2PID,
			"successful_fetches", cameraSummary.SuccessfulFetches,
			"connection_error", cameraSummary.ConnectionError,
			"fetch_errors_count", len(cameraSummary.FetchErrors),
		)

		state := camerastatus.StatusConnected
		if cameraSummary.ConnectionError != "" {
			state = camerastatus.StatusDisconnected
		} else if len(cameraSummary.FetchErrors) > 0 && cameraSummary.SuccessfulFetches == 0 {
			state = camerastatus.StatusFetchError
		}
		ts.cameraStatusMap.Update(cameraSummary.CameraID, state)
		fetchStates[cameraSummary.CameraID] = state
	}
	return fetchStates
}

func (ts *TenantService) FetchAllMissingCCData(ctx context.Context) error {
	// TODO: Base this window on how long cameras keep their data, and move it to constants. The
	// scheduler never fetches days a camera missed more than 7 days ago.
	startDate := civil.DateOf(time.Now()).AddDays(-7)
	endDate := civil.DateOf(time.Now()).AddDays(1)

	cameras, err := ts.Cameras(ctx)
	if err != nil {
		return fmt.Errorf("error while fetching cameras: %w", err)
	}

	fetchRequest, err := ts.BuildUniformActivityFetchParams(cameras, startDate, endDate, models.AllDetectionTypes, models.AllCrossTypes)
	if err != nil {
		return fmt.Errorf("error while building uniform activity fetch params: %w", err)
	}
	// The states are already in the status map, which is where the scheduler reports them.
	_, err = ts.FillMissingCameraCCActivity(ctx, fetchRequest)
	return err
}

func (ts *TenantService) CamerasStatus() map[uint]camerastatus.CameraStatus {
	return ts.cameraStatusMap.Snapshot()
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
		credentials, err := ts.tenantSecrets.CameraCredentials(camera.RaySharp.P2PID)
		if err != nil {
			return ActivityFetchParams{}, fmt.Errorf("error getting camera credentials for camera %d (p2p_id: %s): %w", camera.ID, camera.RaySharp.P2PID, err)
		}
		cameraFetchCriterias = append(cameraFetchCriterias, CameraFetchCriteria{
			CameraID:       camera.ID,
			Username:       credentials.Username,
			Password:       credentials.Password,
			Details:        *camera.RaySharp,
			FetchCriterias: fetchCriterias,
		})
	}

	return ActivityFetchParams{
		CameraFetchCriterias: cameraFetchCriterias,
	}, nil
}
