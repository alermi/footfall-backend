package service

import (
	"context"
	"errors"
	"fmt"
	"github.com/alermi/footfall-backend/internal/cameraproxy"
	"github.com/alermi/footfall-backend/internal/constants"
	"github.com/alermi/footfall-backend/internal/models"
	"github.com/alermi/footfall-backend/internal/storage"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"
)

type CameraActivityServiceFactory struct {
	tenantStore              tenantStore
	cameraActivityRepository cameraActivityRepository
	tenantSecretsFactory     storage.TenantSecretsFactory
}

func NewCameraActivityServiceFactory(
	tenantStore tenantStore,
	cameraActivityRepository cameraActivityRepository,
	tenantSecretsFactory storage.TenantSecretsFactory,
) *CameraActivityServiceFactory {
	return &CameraActivityServiceFactory{
		tenantStore:              tenantStore,
		cameraActivityRepository: cameraActivityRepository,
		tenantSecretsFactory:     tenantSecretsFactory,
	}
}

func (f *CameraActivityServiceFactory) ForTenant(tenantID uuid.UUID) (*CameraActivityService, error) {
	secretsStorage, err := f.tenantSecretsFactory.ForTenant(tenantID)
	if err != nil {
		return nil, fmt.Errorf("error creating tenant secrets storage while building camera activity service: %w", err)
	}
	return NewCameraActivityService(tenantID, f.tenantStore, f.cameraActivityRepository, secretsStorage), nil
}

type tenantSecretsStorage interface {
	GetCameraCredentials(p2pId string) (models.CameraCredentials, error)
}

type tenantStore interface {
	WithTenantTx(context.Context, uuid.UUID, func(storage.TenantTx) error) error
}

type cameraActivityRepository interface {
	GetCameraDailyCrossCountsInRange(tx storage.TenantTx, cameraID uint, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]models.CameraDailyCrossCount, error)
	GetFinalizedCameraDailyCrossCountsInRange(tx storage.TenantTx, cameraID uint, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]models.CameraDailyCrossCount, error)
	UpsertCameraDailyCrossCounts(tx storage.TenantTx, data []models.CameraDailyCrossCount) error
}

type ActivityFetcher interface {
	FetchActivityData(ctx context.Context, fetchParams cameraproxy.FetchParams) (cameraproxy.FetchOutput, error)
	CheckCameraConnection(ctx context.Context, credentials models.CameraCredentials, config models.CameraConnectionConfig) error
}

type CameraActivityService struct {
	tenantID                 uuid.UUID
	tenantStore              tenantStore
	cameraActivityRepository cameraActivityRepository
	tenantSecrets            tenantSecretsStorage
}

func NewCameraActivityService(tenantID uuid.UUID, tenantStore tenantStore, cameraActivityRepository cameraActivityRepository, tenantSecrets tenantSecretsStorage) *CameraActivityService {
	return &CameraActivityService{tenantID, tenantStore, cameraActivityRepository, tenantSecrets}
}

func (am *CameraActivityService) GetCameraDailyCrossCountsInRange(ctx context.Context, cameraID uint, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]models.CameraDailyCrossCount, error) {
	var crossCounts []models.CameraDailyCrossCount
	if err := am.tenantStore.WithTenantTx(ctx, am.tenantID, func(tx storage.TenantTx) error {
		var err error
		crossCounts, err = am.cameraActivityRepository.GetCameraDailyCrossCountsInRange(tx, cameraID, startDate, endDate, crossType, detectionType)
		return err
	}); err != nil {
		return nil, err
	}
	return crossCounts, nil
}

func (am *CameraActivityService) GetFinalizedCameraDailyCrossCountsInRange(ctx context.Context, cameraID uint, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]models.CameraDailyCrossCount, error) {
	var crossCounts []models.CameraDailyCrossCount
	if err := am.tenantStore.WithTenantTx(ctx, am.tenantID, func(tx storage.TenantTx) error {
		var err error
		crossCounts, err = am.cameraActivityRepository.GetFinalizedCameraDailyCrossCountsInRange(tx, cameraID, startDate, endDate, crossType, detectionType)
		return err
	}); err != nil {
		return nil, err
	}
	return crossCounts, nil
}

func (am *CameraActivityService) upsertCameraDailyCrossCounts(ctx context.Context, data []models.CameraDailyCrossCount) error {
	return am.tenantStore.WithTenantTx(ctx, am.tenantID, func(tx storage.TenantTx) error {
		return am.cameraActivityRepository.UpsertCameraDailyCrossCounts(tx, data)
	})
}

// End Date exclusive, start date inclusive
// TODO: Maybe we should not reimplement this GetCameraDailyCrossCountsInRange function here

func (am *CameraActivityService) findFinalizedDates(ctx context.Context, cameraID uint, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]civil.Date, error) {
	foundCounts, err := am.GetFinalizedCameraDailyCrossCountsInRange(ctx, cameraID, startDate, endDate, crossType, detectionType)
	if err != nil {
		return nil, err
	}

	dates := make([]civil.Date, len(foundCounts))
	for i, count := range foundCounts {
		dates[i] = count.Date
	}
	return dates, nil
}

// End Date exclusive, start date inclusive
func (am *CameraActivityService) findDatesToBeFetched(ctx context.Context, cameraID uint, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]civil.Date, error) {
	finalizedDates, err := am.findFinalizedDates(ctx, cameraID, startDate, endDate, crossType, detectionType)
	if err != nil {
		return nil, err
	}

	// TODO: Implement more efficient search in ordered filledDates
	existsMap := map[civil.Date]bool{}
	for _, date := range finalizedDates {
		existsMap[date] = true
	}
	expectedDays := endDate.DaysSince(startDate)
	if expectedDays < 0 {
		return nil, errors.New("end date must be after start date")
	}
	missingDates := make([]civil.Date, 0, expectedDays)
	currDate := startDate

	for currDate.Compare(endDate) == -1 {
		if !existsMap[currDate] {
			missingDates = append(missingDates, currDate)
		}

		//TODO: Avoid append so many times. Create larger slice and return subslice instead
		currDate = currDate.AddDays(1)
	}
	return missingDates, nil
}

func (am *CameraActivityService) FetchMissingActivity(
	ctx context.Context,
	fetchRequest ActivityFetchParams,
	activityFetcher ActivityFetcher,
) (cameraproxy.FetchOutput, error) {
	if len(fetchRequest.CameraFetchCriterias) == 0 {
		return cameraproxy.FetchOutput{}, nil
	}

	numCameras := len(fetchRequest.CameraFetchCriterias)
	cameraFetchGroups := make([]cameraproxy.CameraFetchGroup, 0, numCameras)

	for _, cameraFetchCriteria := range fetchRequest.CameraFetchCriterias {
		fetchGroups := make([]cameraproxy.FetchGroup, 0, len(cameraFetchCriteria.FetchCriterias))
		for _, fetchCriteria := range cameraFetchCriteria.FetchCriterias {
			missingDates, err := am.findDatesToBeFetched(ctx, cameraFetchCriteria.CameraID, fetchCriteria.StartDate, fetchCriteria.EndDate, fetchCriteria.CrossType, fetchCriteria.DetectionType)
			if err != nil {
				return cameraproxy.FetchOutput{}, err
			}
			if len(missingDates) == 0 {
				continue
			}

			fetchGroups = append(fetchGroups, cameraproxy.FetchGroup{
				Dates:         missingDates,
				DetectionType: fetchCriteria.DetectionType,
				CrossType:     fetchCriteria.CrossType,
			})

		}
		cameraFetchGroups = append(cameraFetchGroups, cameraproxy.CameraFetchGroup{
			CameraID:         cameraFetchCriteria.CameraID,
			FetchGroups:      fetchGroups,
			Username:         cameraFetchCriteria.Username,
			Password:         cameraFetchCriteria.Password,
			ConnectionConfig: cameraFetchCriteria.ConnectionConfig,
		})
	}
	//TODO: Pull out the hard coded options
	fetchOutput, err := activityFetcher.FetchActivityData(ctx, cameraproxy.FetchParams{
		CameraFetchGroups:             cameraFetchGroups,
		NumConcurrentConnectedCameras: 3,
		NumTriesPerFetch:              3,
		NumConcurrentFetchesPerCamera: 5,
		TimeoutPerFetch:               constants.FETCH_CC_TIMEOUT,
	})
	return fetchOutput, err
}

func (am *CameraActivityService) StoreFetchedActivity(
	ctx context.Context,
	activities []cameraproxy.ActivityFetchResult,
	dataFinalizer func(civil.Date) bool,
) error {
	crossCountEntries := make([]models.CameraDailyCrossCount, 0, len(activities))
	for _, result := range activities {
		crossCountEntries = append(crossCountEntries, models.CameraDailyCrossCount{
			CameraDailyCrossCountKey: models.CameraDailyCrossCountKey{
				CameraId:      result.CameraId,
				Date:          result.Date,
				CrossType:     result.CrossType,
				DetectionType: result.DetectionType,
			},
			HourlyData:  result.HourlyData,
			IsFinalized: dataFinalizer(result.Date),
		})
	}

	if err := am.upsertCameraDailyCrossCounts(ctx, crossCountEntries); err != nil {
		return fmt.Errorf("error on upserting activity data: %v", err)
	}
	return nil
}

type CameraFetchCriteria struct {
	CameraID         uint
	FetchCriterias   []FetchCriteria
	Username         string
	Password         string
	ConnectionConfig models.CameraConnectionConfig
}
type FetchCriteria struct {
	StartDate     civil.Date
	EndDate       civil.Date
	DetectionType models.DetectionType
	CrossType     models.CrossType
}

type ActivityFetchParams struct {
	CameraFetchCriterias []CameraFetchCriteria
}
