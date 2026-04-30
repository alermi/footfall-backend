package service

import (
	"context"
	"errors"
	"fmt"
	"go-listen/internal/cameraproxy"
	"go-listen/internal/constants"
	"go-listen/internal/models"
	"go-listen/internal/storage"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"
)

type tenantSecretsStorage interface {
	GetCameraCredentials(p2pId string) (string, string, error)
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
	FetchActivityData(ctx context.Context, fetchParams cameraproxy.FetchParams) ([]cameraproxy.ActivityFetchResult, error)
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

func (am *CameraActivityService) FillMissingCCActivity(ctx context.Context, fetchRequest ActivityFetchParams, activityFetcher ActivityFetcher, dataFinalizer func(civil.Date) bool) error {
	if len(fetchRequest.CameraFetchCriterias) == 0 {
		return nil
	}

	numCameras := len(fetchRequest.CameraFetchCriterias)
	cameraFetchGroups := make([]cameraproxy.CameraFetchGroup, 0, numCameras)

	for _, cameraFetchCriteria := range fetchRequest.CameraFetchCriterias {
		fetchGroups := make([]cameraproxy.FetchGroup, 0, len(cameraFetchCriteria.FetchCriterias))
		for _, fetchCriteria := range cameraFetchCriteria.FetchCriterias {
			missingDates, err := am.findDatesToBeFetched(ctx, cameraFetchCriteria.CameraID, fetchCriteria.StartDate, fetchCriteria.EndDate, fetchCriteria.CrossType, fetchCriteria.DetectionType)
			if err != nil {
				return err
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
	fetchResults, fetchErrors := activityFetcher.FetchActivityData(ctx, cameraproxy.FetchParams{
		CameraFetchGroups:             cameraFetchGroups,
		NumConcurrentConnectedCameras: 3,
		NumTriesPerFetch:              3,
		NumConcurrentFetchesPerCamera: 5,
		TimeoutPerFetch:               constants.FETCH_CC_TIMEOUT,
	})

	crossCountEntries := make([]models.CameraDailyCrossCount, 0, len(fetchResults))
	for _, result := range fetchResults {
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
		upsertError := fmt.Errorf("error on upserting activity data: %v", err)
		return errors.Join(upsertError, fetchErrors)
	}

	//TODO: Handle error
	// wg.Wait()
	return fetchErrors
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

func (am *CameraActivityService) BuildUniformActivityFetchParams(cameras []models.Camera, startDate civil.Date, endDate civil.Date, detectionTypes []models.DetectionType, crossTypes []models.CrossType) (ActivityFetchParams, error) {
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
		username, password, err := am.tenantSecrets.GetCameraCredentials(camera.P2pId)
		if err != nil {
			return ActivityFetchParams{}, fmt.Errorf("error getting camera credentials: %w", err)
		}
		cameraFetchCriterias = append(cameraFetchCriterias, CameraFetchCriteria{
			CameraID:         camera.ID,
			Username:         username,
			Password:         password,
			ConnectionConfig: camera.CameraConnectionConfig,
			FetchCriterias:   fetchCriterias,
		})
	}

	return ActivityFetchParams{
		CameraFetchCriterias: cameraFetchCriterias,
	}, nil
}
