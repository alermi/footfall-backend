package activitymanager

import (
	"context"
	"errors"
	"fmt"
	"go-listen/internal/constants"
	"go-listen/internal/models"
	"log/slog"
	"sync"
	"time"

	"cloud.google.com/go/civil"
)

type cameraActivityClient interface {
	GetCameraModel() models.Camera
	Connect(ctx context.Context, username string, password string) error
	Disconnect(ctx context.Context) error
	FetchCrossCountingDailyStat(ctx context.Context, date civil.Date, detectionType models.DetectionType, crossType models.CrossType, timeout time.Duration) ([]int32, error)
}

type tenantDB interface {
	InsertCameraDailyCrossCounts(data []*models.CameraDailyCrossCount) error
	GetCameraDailyCrossCountsInRange(camera *models.Camera, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]models.CameraDailyCrossCount, error)
}

type tenantSecretsStorage interface {
	GetCameraCredentials(p2pId string) (string, string, error)
}

type ActivityManager struct {
	tenantDB             tenantDB
	tenantSecretsStorage tenantSecretsStorage
}

func NewActivityManager(storage tenantDB, secretsStorage tenantSecretsStorage) *ActivityManager {
	return &ActivityManager{storage, secretsStorage}
}

// End Date exclusive, start date inclusive
// func (am *ActivityManager) FetchMissingActivityData(camera *models.Camera, username string, password string, startDate civil.Date, endDate civil.Date, detectionType string, storage *storage.Storage) error {
// }

// End Date exclusive, start date inclusive
func (am *ActivityManager) findFilledDates(camera *models.Camera, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]civil.Date, error) {
	foundCounts, err := am.tenantDB.GetCameraDailyCrossCountsInRange(camera, startDate, endDate, crossType, detectionType)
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
func (am *ActivityManager) findMissingDates(camera *models.Camera, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]civil.Date, error) {
	filledDates, err := am.findFilledDates(camera, startDate, endDate, crossType, detectionType)
	if err != nil {
		return nil, err
	}

	// TODO: Implement more efficient search in ordered filledDates
	existsMap := map[civil.Date]bool{}
	for i := range filledDates {
		existsMap[filledDates[i]] = true
	}

	missingDates := []civil.Date{}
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

func (am *ActivityManager) FetchMissingCCActivity(ctx context.Context, cameraHandler cameraActivityClient, startDate civil.Date, endDate civil.Date, detectionType models.DetectionType) error {
	camera := cameraHandler.GetCameraModel()

	username, password, err := am.tenantSecretsStorage.GetCameraCredentials(camera.P2pId)
	if err != nil {
		return err
	}
	//TODO: Probably get this context from the caller
	if err := cameraHandler.Connect(ctx, username, password); err != nil {
		slog.Error("Error on camera connect", "error", err, "camera_id", camera.ID, "camera_p2p_id", camera.P2pId)
		//TODO: Handle
		//TODO: Separate destroy device from disconnect and call destroy. Or else, we will never destroy devices that fail to connect
		cameraHandler.Disconnect(ctx)
		return err
	}
	defer cameraHandler.Disconnect(ctx)
	//TODO: Pull out the hard coded options
	crossInOptions := ccFetchParameters{
		startDate:            startDate,
		endDate:              endDate,
		detectionType:        detectionType,
		crossType:            models.CrossTypeIn,
		numConcurrentFetches: 20,
		numTriesPerFetch:     3,
		timeoutPerFetch:      constants.FETCH_CC_TIMEOUT,
	}
	//TODO: Pull out the hard coded options
	crossOutOptions := ccFetchParameters{
		startDate:            startDate,
		endDate:              endDate,
		detectionType:        detectionType,
		crossType:            models.CrossTypeOut,
		numConcurrentFetches: 20,
		numTriesPerFetch:     3,
		timeoutPerFetch:      constants.FETCH_CC_TIMEOUT,
	}
	crossInError := am.fetchAndStoreMissingCCType(ctx, cameraHandler, crossInOptions)
	crossOutError := am.fetchAndStoreMissingCCType(ctx, cameraHandler, crossOutOptions)
	//TODO: Handle error
	// wg.Wait()
	return errors.Join(crossInError, crossOutError)
}

type ccFetchParameters struct {
	startDate            civil.Date
	endDate              civil.Date
	detectionType        models.DetectionType
	crossType            models.CrossType
	numConcurrentFetches int
	numTriesPerFetch     int
	timeoutPerFetch      time.Duration
}

func (am *ActivityManager) fetchAndStoreMissingCCType(ctx context.Context, cameraHandler cameraActivityClient, fetchParams ccFetchParameters) error {
	//TODO: Validate other parameters
	if fetchParams.numConcurrentFetches < 1 {
		return errors.New("number of concurrent fetches must not be less than 1")
	}
	if fetchParams.numTriesPerFetch < 1 {
		return errors.New("number of tries per fetch must not be less than 1")
	}
	startTime := time.Now()

	camera := cameraHandler.GetCameraModel()
	missingDates, err := am.findMissingDates(&camera, fetchParams.startDate, fetchParams.endDate, fetchParams.crossType, fetchParams.detectionType)
	if err != nil {
		return err
	}
	if len(missingDates) == 0 {
		return nil
	}

	numDatesToFetch := len(missingDates)

	semaphore := make(chan struct{}, fetchParams.numConcurrentFetches)
	fetchResults := make([]*models.CameraDailyCrossCount, numDatesToFetch)
	var fetchErrors []error
	var errorMutex sync.Mutex
	var wg sync.WaitGroup

	for i := 0; i < numDatesToFetch; i++ {
		wg.Add(1)
		semaphore <- struct{}{}
		date := missingDates[i]
		go func(index int, date civil.Date) {
			defer wg.Done()
			defer func() { <-semaphore }()
			val, err := fetchWithRetry(ctx, cameraHandler, date, fetchParams.detectionType, fetchParams.crossType, fetchParams.numTriesPerFetch, fetchParams.timeoutPerFetch)
			if err != nil {
				errorMutex.Lock()
				defer errorMutex.Unlock()
				fetchErrors = append(fetchErrors, err)
				return
			}
			//TODO: Validate the inputs including the array length

			fetchResults[index] = &models.CameraDailyCrossCount{
				CameraId:      camera.ID,
				CrossType:     fetchParams.crossType,
				DetectionType: fetchParams.detectionType,
				Date:          date,
				HourlyData:    val,
			}

		}(i, date)
	}
	wg.Wait()

	endTime := time.Now()
	slog.Debug("Time taken to fetch data", "duration_seconds", endTime.Sub(startTime).Seconds())
	if err := am.tenantDB.InsertCameraDailyCrossCounts(fetchResults); err != nil {
		insertError := fmt.Errorf("error on insert data for camera %v, crossType %v, detectionType %v: %v", camera.ID, fetchParams.crossType, fetchParams.detectionType, err)
		allErrors := append([]error{insertError}, fetchErrors...)
		return errors.Join(allErrors...)
	}

	return errors.Join(fetchErrors...)
}

func fetchWithRetry(
	ctx context.Context,
	cameraActivityClient cameraActivityClient,
	date civil.Date,
	detectionType models.DetectionType,
	crossType models.CrossType,
	numTries int,
	timeout time.Duration,
) ([]int32, error) {
	var errs []error
	for i := 0; i < numTries; i++ {
		val, err := cameraActivityClient.FetchCrossCountingDailyStat(ctx, date, detectionType, crossType, timeout)
		if err == nil {
			return val, nil
		}
		errs = append(errs, err)
	}
	return nil, fmt.Errorf("fetching CC stats failed after %d attempts for date=%v detectionType=%v crossType=%v: %w", numTries, date, detectionType, crossType, errors.Join(errs...))
}
