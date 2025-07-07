package activitymanager

import (
	"context"
	"errors"
	"fmt"
	"go-listen/internal/camerahandler"
	"go-listen/internal/models"
	"go-listen/internal/storage"
	"log"
	"sync"
	"time"

	"cloud.google.com/go/civil"
	"github.com/lib/pq"
)

type CCDatesNotFetchedError struct {
	Camera           *models.Camera
	DetectionType    string
	CrossType        string
	MissingDateCount int
}

func (e *CCDatesNotFetchedError) Error() string {
	return fmt.Sprintf("Camera %v, DetectionType %v, CrossType %v: %d dates not fetched", e.Camera.ID, e.DetectionType, e.CrossType, e.MissingDateCount)
}

type ActivityManager struct {
	tenantStorage *storage.TenantStorageConnection
}

func NewActivityManager(storage *storage.TenantStorageConnection) *ActivityManager {
	return &ActivityManager{storage}
}

// End Date exclusive, start date inclusive
// func (am *ActivityManager) FetchMissingActivityData(camera *models.Camera, username string, password string, startDate civil.Date, endDate civil.Date, detectionType string, storage *storage.Storage) error {
// }

// End Date exclusive, start date inclusive
func (am *ActivityManager) findFilledDates(camera *models.Camera, startDate civil.Date, endDate civil.Date, crossType string, detectionType string) ([]civil.Date, error) {
	foundCounts, err := am.tenantStorage.GetCameraDailyCrossCountsInRange(camera, startDate, endDate, crossType, detectionType)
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
func (am *ActivityManager) findMissingDates(camera *models.Camera, startDate civil.Date, endDate civil.Date, crossType string, detectionType string) ([]civil.Date, error) {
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

func (am *ActivityManager) FetchMissingCCActivity(cameraHandler camerahandler.CameraHandler, startDate civil.Date, endDate civil.Date, detectionType string) error {
	camera := cameraHandler.GetCameraModel()

	username, password, err := am.tenantStorage.GetCameraCredentials(camera.P2pId)
	if err != nil {
		return err
	}
	//TODO: Probably get this context from the caller
	if err := cameraHandler.Connect(context.Background(), username, password); err != nil {
		log.Printf("Error on camera connect: %v", err)
		//TODO: Handle
		//TODO: Separate destroy device from disconnect and call destroy. Or else, we will never destroy devices that fail to connect
		cameraHandler.Disconnect()
		return err
	}
	defer cameraHandler.Disconnect()
	crossInError := am.fetchAndStoreMissingCCType(cameraHandler, startDate, endDate, detectionType, "Cross In")
	crossOutError := am.fetchAndStoreMissingCCType(cameraHandler, startDate, endDate, detectionType, "Cross Out")
	//TODO: Handle error
	// wg.Wait()
	return errors.Join(crossInError, crossOutError)
}

// TODO: Clean up this function. It is too long and has too many responsibilities
func (am *ActivityManager) fetchAndStoreMissingCCType(cameraHandler camerahandler.CameraHandler, startDate civil.Date, endDate civil.Date, detectionType string, crossType string) error {
	camera := cameraHandler.GetCameraModel()

	missingDates, err := am.findMissingDates(&camera, startDate, endDate, crossType, detectionType)
	if err != nil {
		return err
	}
	startTime := time.Now()
	numRetries := 3
	ctx := context.Background()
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
		var crossCountCollectorMutex sync.Mutex

		k := 0
		for j := 0; j < len(missingDates); j += batchSize {
			log.Println("Batch:", k)
			k++
			end := j + batchSize
			if end > len(missingDates) {
				end = len(missingDates)
			}
			collectedCrossCounts := make([]*models.CameraDailyCrossCount, 0, end-j)
			wg := new(sync.WaitGroup)
			for l, date := range missingDates[j:end] {
				wg.Add(1)
				go func(date civil.Date, index int, cameraId uint) {
					defer wg.Done()
					data, err := cameraHandler.FetchCrossCountingDailyStat(ctx, date, detectionType, crossType, 30*time.Second, 0)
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
					crossCountCollectorMutex.Lock()
					collectedCrossCounts = append(collectedCrossCounts, &models.CameraDailyCrossCount{
						CameraId:      cameraId,
						CrossType:     crossType,
						DetectionType: detectionType,
						Date:          date,
						HourlyData:    data,
					})
					crossCountCollectorMutex.Unlock()

				}(date, l, camera.ID)
			}
			wg.Wait()

			log.Println("collectedCrossCounts", collectedCrossCounts)
			log.Println("Inserting for dates: ", missingDates[j:end])
			//TODO: Dont make the rest of the flow to wait for this to finish
			//Be careful. There might be null values in the slice, for those dates that were not fetched successfully
			if err := am.tenantStorage.InsertCameraDailyCrossCounts(collectedCrossCounts); err != nil {
				log.Printf("Warning: Error on insert data for camera %v, crossType %v, detectionType %v: %v", camera.ID, crossType, detectionType, err)
				//TODO: Handle this error better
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

func processCrossCountingDailyResponse(cameraId uint, crossType string, detectionType string, date civil.Date, crossCountingDailyData []int32, storage *storage.TenantStorageConnection) error {
	//TODO: Validate all the inputs including the array length
	// return nil
	dbCrossCountModel := models.CameraDailyCrossCount{
		CameraId:      cameraId,
		CrossType:     crossType,
		DetectionType: detectionType,
		Date:          date,
		HourlyData:    pq.Int32Array(crossCountingDailyData),
	}
	return storage.InsertCameraDailyCrossCount(&dbCrossCountModel)

}
