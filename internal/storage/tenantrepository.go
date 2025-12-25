package storage

import (
	"errors"
	"go-listen/internal/models"

	"cloud.google.com/go/civil"
)

type TenantRepository struct{}

func (tr *TenantRepository) InsertCameraGrouping(tx TenantTx, cameraGrouping *models.CameraGrouping) error {
	if cameraGrouping == nil {
		return errors.New("cameraGrouping cannot be nil")
	}
	return tx.Gorm().Create(cameraGrouping).Error
}

func (tr *TenantRepository) InsertCamera(tx TenantTx, camera *models.Camera) error {
	if camera == nil {
		return errors.New("camera cannot be nil")
	}
	return tx.Gorm().Create(camera).Error
}

func (tr *TenantRepository) DeleteCamera(tx TenantTx, cameraID uint) error {
	query := tx.Gorm().Delete(&models.Camera{ID: cameraID})
	if query.Error != nil {
		return query.Error
	}
	if query.RowsAffected == 0 {
		return errors.New("camera not found")
	}
	return nil
}

func (tr *TenantRepository) GetCameraById(tx TenantTx, cameraId uint) (*models.Camera, error) {
	var camera models.Camera
	if err := tx.Gorm().Where("id = ?", cameraId).First(&camera).Error; err != nil {
		return nil, err
	}
	return &camera, nil
}

func (tr *TenantRepository) GetAllCameraGroups(tx TenantTx) ([]models.CameraGrouping, error) {
	var cameraGroupings []models.CameraGrouping
	if err := tx.Gorm().Preload("Cameras").Find(&cameraGroupings).Error; err != nil {
		return nil, err
	}
	return cameraGroupings, nil
}

func (tr *TenantRepository) InsertCameraDailyCrossCount(tx TenantTx, data *models.CameraDailyCrossCount) error {
	if data == nil {
		return errors.New("data cannot be nil")
	}
	return tx.Gorm().Create(data).Error
}

// TODO: Reconsider the batch size. Is it even necessary?
func (tr *TenantRepository) InsertCameraDailyCrossCounts(tx TenantTx, data []*models.CameraDailyCrossCount) error {
	// Filter out nil entries defensively before attempting a batch insert
	filtered := make([]*models.CameraDailyCrossCount, 0, len(data))
	for _, d := range data {
		if d != nil {
			filtered = append(filtered, d)
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	return tx.Gorm().CreateInBatches(filtered, 100).Error
}

// End date exclusive, start date inclusive
// TODO: Probably change to a pointer array or pointer to an array (return type)
func (tr *TenantRepository) GetCameraDailyCrossCountsInRange(tx TenantTx, cameraID uint, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]models.CameraDailyCrossCount, error) {
	foundActivities := []models.CameraDailyCrossCount{}
	result := tx.Gorm().
		Where(models.ColCameraDailyCrossCountCameraId+" = ?", cameraID).
		Where(models.ColCameraDailyCrossCountCrossType+" = ?", crossType).
		Where(models.ColCameraDailyCrossCountDetectionType+" = ?", detectionType).
		Where(models.ColCameraDailyCrossCountDate+" >= ?", startDate).
		Where(models.ColCameraDailyCrossCountDate+" < ?", endDate).
		Order(models.ColCameraDailyCrossCountDate).
		Find(&foundActivities)
	if result.Error != nil {
		return nil, result.Error
	}
	return foundActivities, nil
}

func (tr *TenantRepository) GetAllCameraDailyCrossCountsInRange(tx TenantTx, startDate civil.Date, endDate civil.Date) ([]models.CameraDailyCrossCount, error) {
	foundActivities := []models.CameraDailyCrossCount{}
	result := tx.Gorm().
		Preload("Camera").
		Preload("Camera.CameraGrouping").
		Where(models.ColCameraDailyCrossCountDate+" >= ?", startDate).
		Where(models.ColCameraDailyCrossCountDate+" < ?", endDate).
		Order(models.ColCameraDailyCrossCountDate).
		Find(&foundActivities)
	if result.Error != nil {
		return nil, result.Error
	}
	return foundActivities, nil
}

func (tr *TenantRepository) MigrateTenantSchema(tx TenantTx) error {
	return tx.Gorm().AutoMigrate(
		&models.CameraGrouping{},
		&models.Camera{},
		&models.CameraDailyCrossCount{},
	)
}
