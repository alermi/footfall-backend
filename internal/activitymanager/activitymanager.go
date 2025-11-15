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

type CCFetchError struct {
	Camera        *models.Camera
	DetectionType models.DetectionType
	CrossType     models.CrossType
	Date          civil.Date
	Err           error
}

type CCInsertError struct {
	Camera        *models.Camera
	DetectionType models.DetectionType
	CrossType     models.CrossType
	Err           error
}

type cameraActivityClient interface {
	GetCameraModel() models.Camera
	Connect(ctx context.Context, username string, password string) error
	Disconnect(ctx context.Context) error
	FetchCrossCountingDailyStat(ctx context.Context, date civil.Date, detectionType models.DetectionType, crossType models.CrossType, timeout time.Duration, retryCount int) ([]int32, error)
}

func (e *CCFetchError) Error() string {
	return fmt.Sprintf("Camera %v, DetectionType %v, CrossType %v, Date %v: fetch error - %v", e.Camera.ID, e.DetectionType, e.CrossType, e.Date, e.Err)
}

func (e *CCInsertError) Error() string {
	return fmt.Sprintf("Camera %v, DetectionType %v, CrossType %v: insert error - %v", e.Camera.ID, e.DetectionType, e.CrossType, e.Err)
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

	var allFetchErrors []*CCFetchError
	var insertErrors []*CCInsertError

	for i := 0; i < numRetries; i++ {
		if len(missingDates) == 0 {
			log.Printf("No missing dates for camera %v, crossType %v, detectionType %v", camera.ID, crossType, detectionType)
			break
		}

		log.Printf("Fetching %v missing dates for camera %v, crossType %v, detectionType %v (Try %v)", len(missingDates), camera.ID, crossType, detectionType, i+1)

		// Track fetch errors for this retry iteration
		var fetchErrors []*CCFetchError
		var fetchErrorsMutex sync.Mutex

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

						// Add this fetch error for potential retry
						fetchError := &CCFetchError{
							Camera:        &camera,
							DetectionType: detectionType,
							CrossType:     crossType,
							Date:          date,
							Err:           err,
						}
						fetchErrorsMutex.Lock()
						//TODO: Validate the inputs including the array length
						fetchErrors = append(fetchErrors, fetchError)
						fetchErrorsMutex.Unlock()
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

			// Handle insert errors immediately - no retry
			if err := am.tenantDB.InsertCameraDailyCrossCounts(collectedCrossCounts); err != nil {
				log.Printf("Error on insert data for camera %v, crossType %v, detectionType %v: %v", camera.ID, crossType, detectionType, err)
				insertError := &CCInsertError{
					Camera:        &camera,
					DetectionType: detectionType,
					CrossType:     crossType,
					Err:           err,
				}
				insertErrors = append(insertErrors, insertError)
			}
		}

		// Add fetch errors from this iteration to the cumulative list
		allFetchErrors = append(allFetchErrors, fetchErrors...)

		// Update missingDates to only contain dates that failed this iteration (for retry)
		var nextRetryDates []civil.Date
		for _, fetchErr := range fetchErrors {
			nextRetryDates = append(nextRetryDates, fetchErr.Date)
		}
		missingDates = nextRetryDates
	}

	endTime := time.Now()
	log.Println("Time taken to fetch data in seconds:", endTime.Sub(startTime).Seconds())

	// Combine all errors
	var combinedErrors []error

	// Add insert errors (these are not retried)
	for _, insertErr := range insertErrors {
		combinedErrors = append(combinedErrors, insertErr)
	}

	// Add final fetch errors (after all retries)
	if len(missingDates) > 0 {
		log.Printf("Warning: After %v retries, %v dates still failed to fetch for camera %v, crossType %v, detectionType %v",
			numRetries, len(missingDates), camera.ID, crossType, detectionType)

		// Find the final fetch errors for dates that still failed
		for _, fetchErr := range allFetchErrors {
			// Only include errors for dates that are still missing after all retries
			for _, stillMissingDate := range missingDates {
				if fetchErr.Date == stillMissingDate {
					combinedErrors = append(combinedErrors, fetchErr)
					break
				}
			}
		}
	}

	if len(combinedErrors) > 0 {
		return errors.Join(combinedErrors...)
	}

	log.Printf("All dates fetched successfully for camera %v, crossType %v, detectionType %v", camera.ID, crossType, detectionType)
	return nil
}
