package storage

import (
	"errors"
	"fmt"
	"github.com/alermi/footfall-backend/internal/models"

	"cloud.google.com/go/civil"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrCameraNotFound         = errors.New("camera not found")
	ErrCameraGroupingNotFound = errors.New("camera grouping not found")
)

type TenantRepository struct{}

func (tr *TenantRepository) InsertCameraGrouping(tx TenantTx, cameraGrouping *models.CameraGrouping) error {
	if cameraGrouping == nil {
		return errors.New("cameraGrouping cannot be nil")
	}
	return tx.Gorm().Create(cameraGrouping).Error
}

func (tr *TenantRepository) AddCameraToGrouping(tx TenantTx, cameraID uint, cameraGroupingID uint) error {
	// The join table's foreign keys accept soft-deleted rows, so both sides are checked through
	// GORM's soft-delete scope first. There's no row lock: a soft delete racing these checks can
	// still leave a link to a deleted row, and every read already hides those.
	if err := tx.Gorm().Where("id = ?", cameraID).First(&models.Camera{}).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("%w: id %d", ErrCameraNotFound, cameraID)
		}
		return err
	}
	if err := tx.Gorm().Where("id = ?", cameraGroupingID).First(&models.CameraGrouping{}).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("%w: id %d", ErrCameraGroupingNotFound, cameraGroupingID)
		}
		return err
	}
	cameraCameraGrouping := models.CameraCameraGrouping{CameraID: cameraID, CameraGroupingID: cameraGroupingID}
	return tx.Gorm().Create(&cameraCameraGrouping).Error
}

func (tr *TenantRepository) InsertCamera(tx TenantTx, camera *models.Camera) error {
	if camera == nil {
		return errors.New("camera cannot be nil")
	}
	return tx.Gorm().Create(camera).Error
}

type ModifyCameraRepositoryRequest struct {
	Port             *int    `json:"port"`
	DdnsIDServerAddr *string `json:"ddns_id_server_addr"`
	P2PType          *string `json:"p2p_type"`
	OemType          *string `json:"oem_type"`
	Protocol         *string `json:"protocol"`
}

func (tr *TenantRepository) ModifyCamera(tx TenantTx, cameraID uint, modifyRequest ModifyCameraRepositoryRequest) error {
	updates := map[string]interface{}{}
	if modifyRequest.Port != nil {
		updates[models.ColCameraPort] = *modifyRequest.Port
	}
	if modifyRequest.DdnsIDServerAddr != nil {
		updates[models.ColCameraDdnsIdServerAddr] = *modifyRequest.DdnsIDServerAddr
	}
	if modifyRequest.P2PType != nil {
		updates[models.ColCameraP2pType] = *modifyRequest.P2PType
	}
	if modifyRequest.OemType != nil {
		updates[models.ColCameraOemType] = *modifyRequest.OemType
	}
	if modifyRequest.Protocol != nil {
		updates[models.ColCameraProtocol] = *modifyRequest.Protocol
	}

	if len(updates) == 0 {
		return nil
	}

	result := tx.Gorm().Model(&models.Camera{}).Where("id = ?", cameraID).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("%w: id %d", ErrCameraNotFound, cameraID)
	}
	return nil
}

func (tr *TenantRepository) DeleteCamera(tx TenantTx, cameraID uint) error {
	query := tx.Gorm().Delete(&models.Camera{ID: cameraID})
	if query.Error != nil {
		return query.Error
	}
	if query.RowsAffected == 0 {
		return fmt.Errorf("%w: id %d", ErrCameraNotFound, cameraID)
	}
	return nil
}

func (tr *TenantRepository) GetCameraById(tx TenantTx, cameraId uint) (*models.Camera, error) {
	var camera models.Camera
	if err := tx.Gorm().Where("id = ?", cameraId).First(&camera).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("%w: id %d", ErrCameraNotFound, cameraId)
		}
		return nil, err
	}
	return &camera, nil
}

func (tr *TenantRepository) GetCameraByIdIncludingGroupings(tx TenantTx, cameraID uint) (*models.Camera, error) {
	var camera models.Camera
	if err := tx.Gorm().Preload("CameraGroupings").Where("id = ?", cameraID).First(&camera).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("%w: id %d", ErrCameraNotFound, cameraID)
		}
		return nil, err
	}
	return &camera, nil
}

func (tr *TenantRepository) GetAllCameras(tx TenantTx) ([]models.Camera, error) {
	var cameras []models.Camera
	if err := tx.Gorm().Find(&cameras).Error; err != nil {
		return nil, err
	}
	return cameras, nil
}

func (tr *TenantRepository) GetAllCamerasIncludingGroupings(tx TenantTx) ([]models.Camera, error) {
	var cameras []models.Camera
	if err := tx.Gorm().Preload("CameraGroupings").Order("id").Find(&cameras).Error; err != nil {
		return nil, err
	}
	return cameras, nil
}

func (tr *TenantRepository) GetAllCameraGroups(tx TenantTx) ([]models.CameraGrouping, error) {
	var cameraGroupings []models.CameraGrouping
	if err := tx.Gorm().Preload("Cameras").Find(&cameraGroupings).Error; err != nil {
		return nil, err
	}
	return cameraGroupings, nil
}

// TODO: Reconsider the batch size. Is it even necessary?
func (tr *TenantRepository) UpsertCameraDailyCrossCounts(tx TenantTx, data []models.CameraDailyCrossCount) error {
	return tx.Gorm().Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: models.ColCameraDailyCrossCountCameraId},
			{Name: models.ColCameraDailyCrossCountDate},
			{Name: models.ColCameraDailyCrossCountCrossType},
			{Name: models.ColCameraDailyCrossCountDetectionType},
		},
		DoUpdates: clause.AssignmentColumns([]string{models.ColCameraDailyCrossCountHourlyData, models.ColCameraDailyCrossCountIsFinalized}),
	}).CreateInBatches(data, 100).Error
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

func (tr *TenantRepository) GetFinalizedCameraDailyCrossCountsInRange(tx TenantTx, cameraID uint, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]models.CameraDailyCrossCount, error) {
	foundActivities := []models.CameraDailyCrossCount{}
	result := tx.Gorm().
		Where(models.ColCameraDailyCrossCountCameraId+" = ?", cameraID).
		Where(models.ColCameraDailyCrossCountCrossType+" = ?", crossType).
		Where(models.ColCameraDailyCrossCountDetectionType+" = ?", detectionType).
		Where(models.ColCameraDailyCrossCountDate+" >= ?", startDate).
		Where(models.ColCameraDailyCrossCountDate+" < ?", endDate).
		Where(models.ColCameraDailyCrossCountIsFinalized+" = ?", true).
		Order(models.ColCameraDailyCrossCountDate).
		Find(&foundActivities)
	if result.Error != nil {
		return nil, result.Error
	}
	return foundActivities, nil
}

func (tr *TenantRepository) GetAllCameraGroupDailyCrossCountsInRange(tx TenantTx, groupingID uint, startDate civil.Date, endDate civil.Date) ([]models.CameraDailyCrossCount, error) {
	cameraIDsInGroup := tx.Gorm().
		Model(&models.CameraCameraGrouping{}).
		Select(models.ColCameraCameraGroupingCameraId).
		Where(models.ColCameraCameraGroupingCameraGroupingId+" = ?", groupingID)

	foundActivities := []models.CameraDailyCrossCount{}
	result := tx.Gorm().
		Joins("Camera").
		Where(`"Camera".id IN (?)`, cameraIDsInGroup).
		Where(models.ColCameraDailyCrossCountDate+" >= ?", startDate).
		Where(models.ColCameraDailyCrossCountDate+" < ?", endDate).
		Order(models.ColCameraDailyCrossCountDate).
		Preload("Camera").
		Find(&foundActivities)
	if result.Error != nil {
		return nil, result.Error
	}
	return foundActivities, nil
}
