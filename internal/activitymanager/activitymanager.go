package activitymanager

import (
	"context"
	"errors"
	"fmt"
	"go-listen/internal/constants"
	"go-listen/internal/models"
	"log"
	"sync"
	"time"

	"cloud.google.com/go/civil"
)

type CCDatesNotFetchedError struct {
	Camera           *models.Camera
	DetectionType    models.DetectionType
	CrossType        models.CrossType
	MissingDateCount int
}

type cameraActivityClient interface {
	GetCameraModel() models.Camera
	Connect(ctx context.Context, username string, password string) error
	Disconnect(ctx context.Context) error
	FetchCrossCountingDailyStat(ctx context.Context, date civil.Date, detectionType models.DetectionType, crossType models.CrossType, timeout time.Duration, retryCount int) ([]int32, error)
}

func (e *CCDatesNotFetchedError) Error() string {
	return fmt.Sprintf("Camera %v, DetectionType %v, CrossType %v: %d dates not fetched", e.Camera.ID, e.DetectionType, e.CrossType, e.MissingDateCount)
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
		log.Printf("Error on camera connect: %v", err)
		//TODO: Handle
		//TODO: Separate destroy device from disconnect and call destroy. Or else, we will never destroy devices that fail to connect
		cameraHandler.Disconnect(ctx)
		return err
	}
	defer cameraHandler.Disconnect(ctx)
	crossInError := am.fetchAndStoreMissingCCType(ctx, cameraHandler, startDate, endDate, detectionType, models.CrossTypeIn)
	crossOutError := am.fetchAndStoreMissingCCType(ctx, cameraHandler, startDate, endDate, detectionType, models.CrossTypeOut)
	//TODO: Handle error
	// wg.Wait()
	return errors.Join(crossInError, crossOutError)
}

// TODO: Clean up this function. It is too long and has too many responsibilities
func (am *ActivityManager) fetchAndStoreMissingCCType(ctx context.Context, cameraHandler cameraActivityClient, startDate civil.Date, endDate civil.Date, detectionType models.DetectionType, crossType models.CrossType) error {
	camera := cameraHandler.GetCameraModel()

	missingDates, err := am.findMissingDates(&camera, startDate, endDate, crossType, detectionType)
	if err != nil {
		return err
	}
	startTime := time.Now()
	numRetries := 3
	batchSize := 100

	for i := 0; i < numRetries; i++ {
		if len(missingDates) == 0 {
			log.Printf("No missing dates for camera %v, crossType %v, detectionType %v", camera.ID, crossType, detectionType)
			break
		}

		log.Printf("Fetching %v missing dates for camera %v, crossType %v, detectionType %v (Try %v)", len(missingDates), camera.ID, crossType, detectionType, i+1)

		// Track failed dates for this retry iteration
		var errorDates []civil.Date
		var errorDatesMutex sync.Mutex

		k := 0
		for j := 0; j < len(missingDates); j += batchSize {
			k++
			end := j + batchSize
			log.Printf("Processing batch %d for camera %v, crossType %v, detectionType %v, dates %v to %v", k, camera.ID, crossType, detectionType, missingDates[j], missingDates[min(end-1, len(missingDates)-1)])

			if end > len(missingDates) {
				end = len(missingDates)
			}
			collectedCrossCounts := make([]*models.CameraDailyCrossCount, end-j)
			wg := new(sync.WaitGroup)
			currentChunk := missingDates[j:end]
			for l, date := range currentChunk {
				wg.Add(1)
				go func(date civil.Date, index int, cameraId uint) {
					defer func() {
						if rec := recover(); rec != nil {
							log.Printf("panic recovered in activitymanager worker for camera %v date %v: %v", cameraId, date, rec)
						}
					}()
					defer wg.Done()
					data, err := cameraHandler.FetchCrossCountingDailyStat(ctx, date, detectionType, crossType, constants.FETCH_CC_TIMEOUT, 0)
					if err != nil {
						log.Printf("Warning: Error on fetch data for date %v: %v", date, err)

						// Add this date to error dates for next retry
						errorDatesMutex.Lock()
						errorDates = append(errorDates, date)
						//TODO: Validate the inputs including the array length
						// collectedCrossCounts

						errorDatesMutex.Unlock()
						return
					}
					newCrossCount := &models.CameraDailyCrossCount{
						CameraId:      cameraId,
						CrossType:     crossType,
						DetectionType: detectionType,
						Date:          date,
						HourlyData:    data,
					}

					collectedCrossCounts[index] = newCrossCount

				}(date, l, camera.ID)
			}
			wg.Wait()

			log.Println("collectedCrossCounts", collectedCrossCounts)
			log.Println("Inserting for dates: ", currentChunk)
			//TODO: Dont make the rest of the flow to wait for this to finish
			if err := am.tenantDB.InsertCameraDailyCrossCounts(collectedCrossCounts); err != nil {
				log.Printf("Warning: Error on insert data for camera %v, crossType %v, detectionType %v: %v", camera.ID, crossType, detectionType, err)
				// Treat insert failure as a failure for this sub-batch's dates so they are retried
				errorDatesMutex.Lock()
				errorDates = append(errorDates, currentChunk...)
				errorDatesMutex.Unlock()

			}

		}

		// Update missingDates to only contain dates that failed this iteration
		missingDates = errorDates
	}

	endTime := time.Now()
	log.Println("Time taken to fetch data in seconds:", endTime.Sub(startTime).Seconds())
	if len(missingDates) > 0 {
		log.Printf("Warning: After %v retries, %v dates still failed to fetch for camera %v, crossType %v, detectionType %v",
			numRetries, len(missingDates), camera.ID, crossType, detectionType)
	}

	//TODO: Delete
	missingDatesAfterFetch, err := am.findMissingDates(&camera, startDate, endDate, crossType, detectionType)
	if err != nil {
		log.Printf("Error on find missing dates after fetch: %v", err)
		return err
	}
	if len(missingDatesAfterFetch) > 0 {
		log.Printf("After fetch, %v missing dates remain for camera %v, crossType %v, detectionType %v in the storage",
			len(missingDatesAfterFetch), camera.ID, crossType, detectionType)
		return &CCDatesNotFetchedError{
			Camera:           &camera,
			DetectionType:    detectionType,
			CrossType:        crossType,
			MissingDateCount: len(missingDatesAfterFetch),
		}
	}

	log.Printf("All dates fetched successfully for camera %v, crossType %v, detectionType %v", camera.ID, crossType, detectionType)

	return nil
}
