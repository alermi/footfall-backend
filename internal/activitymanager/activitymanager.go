package activitymanager

import (
	"go-listen/internal/camerahandler"
	"go-listen/internal/models"
	"go-listen/internal/storage"
	"log"
	"sync"

	"cloud.google.com/go/civil"
)

type ActivityManager struct {
	storage *storage.Storage
}

func NewActivityManager(storage *storage.Storage) *ActivityManager {
	return &ActivityManager{storage}
}

// End Date exclusive, start date inclusive
// func (am *ActivityManager) FetchMissingActivityData(camera *models.Camera, username string, password string, startDate civil.Date, endDate civil.Date, detectionType string, storage *storage.Storage) error {
// }

// End Date exclusive, start date inclusive
func (am *ActivityManager) findFilledDates(camera *models.Camera, startDate civil.Date, endDate civil.Date, crossType string, detectionType string) ([]civil.Date, error) {
	foundCounts, err := am.storage.GetCameraDailyCrossCountsInRange(camera, startDate, endDate, crossType, detectionType)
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
	crossInMissingDates, err := am.findMissingDates(&camera, civil.Date{Year: 2024, Month: 11, Day: 9}, civil.Date{Year: 2024, Month: 11, Day: 11}, "Cross In", detectionType)
	if err != nil {
		return err
	}
	crossOutMissingDates, err := am.findMissingDates(&camera, civil.Date{Year: 2024, Month: 11, Day: 9}, civil.Date{Year: 2024, Month: 11, Day: 11}, "Cross In", detectionType)
	if err != nil {
		return err
	}

	username, password, err := am.storage.GetCameraCredentials(camera.P2pId)
	if err != nil {
		return err
	}
	if err := cameraHandler.Connect(username, password); err != nil {
		log.Printf("Error on camera connect: %v", err)
	}
	defer cameraHandler.Disconnect()
	wg := new(sync.WaitGroup)
	wg.Add(2)

	//TODO: Handle error
	go cameraHandler.FetchAndStoreCCData(crossInMissingDates, detectionType, "Cross In", am.storage, wg)
	go cameraHandler.FetchAndStoreCCData(crossOutMissingDates, detectionType, "Cross Out", am.storage, wg)

	wg.Wait()
	return nil
}
