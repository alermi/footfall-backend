package storage

import (
	"errors"
	"fmt"

	"cloud.google.com/go/civil"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/alermi/footfall-backend/internal/models"
)

var (
	ErrCameraNotFound         = errors.New("camera not found")
	ErrCameraAlreadyExists    = errors.New("camera already exists")
	ErrCameraGroupingNotFound = errors.New("camera grouping not found")
)

type TenantRepository struct{}

func (tr *TenantRepository) InsertCameraGrouping(tx TenantTx, cameraGrouping *models.CameraGrouping) error {
	if cameraGrouping == nil {
		return errors.New("cameraGrouping cannot be nil")
	}
	return tx.Gorm().Create(cameraGrouping).Error
}

func (tr *TenantRepository) RenameCameraGrouping(tx TenantTx, cameraGroupingID uint, name string) error {
	result := tx.Gorm().Model(&models.CameraGrouping{}).Where("id = ?", cameraGroupingID).Update(models.ColCameraGroupingName, name)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("%w: id %d", ErrCameraGroupingNotFound, cameraGroupingID)
	}
	return nil
}

// SetCameraGroupings puts the camera in exactly these groupings. It doesn't fail for a soft-deleted
// camera, because the join table's foreign key accepts one.
func (tr *TenantRepository) SetCameraGroupings(tx TenantTx, cameraID uint, groupingIDs []uint) error {
	groupings := make([]models.CameraGrouping, len(groupingIDs))
	for i, groupingID := range groupingIDs {
		groupings[i].ID = groupingID
	}
	// Link to the groupings only. Without Omit, GORM would first try to insert them as new ones.
	err := tx.Gorm().Model(&models.Camera{ID: cameraID}).
		Omit("CameraGroupings.*").
		Association("CameraGroupings").
		Replace(groupings)
	if violatesForeignKey(err, "fk_camera_camera_grouping_camera_grouping") {
		return fmt.Errorf("%w: one of ids %v: %w", ErrCameraGroupingNotFound, groupingIDs, err)
	}
	return err
}

func checkCameraGroupingExists(tx TenantTx, cameraGroupingID uint) error {
	if err := tx.Gorm().Where("id = ?", cameraGroupingID).First(&models.CameraGrouping{}).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("%w: id %d", ErrCameraGroupingNotFound, cameraGroupingID)
		}
		return err
	}
	return nil
}

func (tr *TenantRepository) InsertCamera(tx TenantTx, camera *models.Camera) error {
	if camera == nil {
		return errors.New("camera cannot be nil")
	}
	if err := tx.Gorm().Create(camera).Error; err != nil {
		// A new camera can only clash on p2p_id, because the database assigns its ID.
		if isPgErrorCode(err, pgCodeUniqueViolation) {
			return fmt.Errorf("%w: p2p_id %s: %w", ErrCameraAlreadyExists, camera.P2PID, err)
		}
		return err
	}
	return nil
}

type ModifyCameraRepositoryRequest struct {
	Port             *int    `json:"port"`
	DDNSIDServerAddr *string `json:"ddns_id_server_addr"`
	P2PType          *string `json:"p2p_type"`
	OEMType          *string `json:"oem_type"`
	Protocol         *string `json:"protocol"`
}

func (tr *TenantRepository) ModifyCamera(tx TenantTx, cameraID uint, modifyRequest ModifyCameraRepositoryRequest) error {
	updates := map[string]interface{}{}
	if modifyRequest.Port != nil {
		updates[models.ColCameraPort] = *modifyRequest.Port
	}
	if modifyRequest.DDNSIDServerAddr != nil {
		updates[models.ColCameraDDNSIDServerAddr] = *modifyRequest.DDNSIDServerAddr
	}
	if modifyRequest.P2PType != nil {
		updates[models.ColCameraP2PType] = *modifyRequest.P2PType
	}
	if modifyRequest.OEMType != nil {
		updates[models.ColCameraOEMType] = *modifyRequest.OEMType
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

// DeleteCameraGrouping deletes the grouping for good, unlike DeleteCamera, which only sets
// deleted_at. The grouping's rows in camera_camera_grouping go first, because their foreign key
// would block the delete.
func (tr *TenantRepository) DeleteCameraGrouping(tx TenantTx, cameraGroupingID uint) error {
	if err := tx.Gorm().
		Where(models.ColCameraCameraGroupingCameraGroupingID+" = ?", cameraGroupingID).
		Delete(&models.CameraCameraGrouping{}).Error; err != nil {
		return err
	}
	query := tx.Gorm().Where("id = ?", cameraGroupingID).Delete(&models.CameraGrouping{})
	if query.Error != nil {
		return query.Error
	}
	if query.RowsAffected == 0 {
		return fmt.Errorf("%w: id %d", ErrCameraGroupingNotFound, cameraGroupingID)
	}
	return nil
}

func (tr *TenantRepository) CameraByID(tx TenantTx, cameraID uint) (*models.Camera, error) {
	var camera models.Camera
	if err := tx.Gorm().Where("id = ?", cameraID).First(&camera).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("%w: id %d", ErrCameraNotFound, cameraID)
		}
		return nil, err
	}
	return &camera, nil
}

// orderByID is for Preload, which runs its own query and doesn't use the outer query's order.
// Without an order, Postgres can return a row in a different place once it's updated, so a renamed
// grouping would jump within the list.
func orderByID(db *gorm.DB) *gorm.DB {
	return db.Order("id")
}

func (tr *TenantRepository) CameraByIDIncludingGroupingsForUpdate(tx TenantTx, cameraID uint) (*models.Camera, error) {
	var camera models.Camera
	if err := tx.Gorm().Clauses(clause.Locking{Strength: "UPDATE"}).Preload("CameraGroupings", orderByID).Where("id = ?", cameraID).First(&camera).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("%w: id %d", ErrCameraNotFound, cameraID)
		}
		return nil, err
	}
	return &camera, nil
}

func (tr *TenantRepository) CameraByIDIncludingGroupings(tx TenantTx, cameraID uint) (*models.Camera, error) {
	var camera models.Camera
	if err := tx.Gorm().Preload("CameraGroupings", orderByID).Where("id = ?", cameraID).First(&camera).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("%w: id %d", ErrCameraNotFound, cameraID)
		}
		return nil, err
	}
	return &camera, nil
}

func (tr *TenantRepository) Cameras(tx TenantTx) ([]models.Camera, error) {
	var cameras []models.Camera
	if err := tx.Gorm().Find(&cameras).Error; err != nil {
		return nil, err
	}
	return cameras, nil
}

func (tr *TenantRepository) CamerasIncludingGroupings(tx TenantTx) ([]models.Camera, error) {
	var cameras []models.Camera
	if err := tx.Gorm().Preload("CameraGroupings", orderByID).Order("id").Find(&cameras).Error; err != nil {
		return nil, err
	}
	return cameras, nil
}

func (tr *TenantRepository) CameraGroups(tx TenantTx) ([]models.CameraGrouping, error) {
	var cameraGroupings []models.CameraGrouping
	if err := tx.Gorm().Preload("Cameras", orderByID).Order("id").Find(&cameraGroupings).Error; err != nil {
		return nil, err
	}
	return cameraGroupings, nil
}

// TODO: Reconsider the batch size. Is it even necessary?
func (tr *TenantRepository) UpsertCameraDailyCrossCounts(tx TenantTx, data []models.CameraDailyCrossCount) error {
	return tx.Gorm().Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: models.ColCameraDailyCrossCountCameraID},
			{Name: models.ColCameraDailyCrossCountDate},
			{Name: models.ColCameraDailyCrossCountCrossType},
			{Name: models.ColCameraDailyCrossCountDetectionType},
		},
		DoUpdates: clause.AssignmentColumns([]string{models.ColCameraDailyCrossCountHourlyData, models.ColCameraDailyCrossCountIsFinalized}),
	}).CreateInBatches(data, 100).Error
}

// End date exclusive, start date inclusive
func (tr *TenantRepository) CameraDailyCrossCountsInRange(tx TenantTx, cameraID uint, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]models.CameraDailyCrossCount, error) {
	foundActivities := []models.CameraDailyCrossCount{}
	result := tx.Gorm().
		Where(models.ColCameraDailyCrossCountCameraID+" = ?", cameraID).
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

func (tr *TenantRepository) FinalizedCameraDailyCrossCountsInRange(tx TenantTx, cameraID uint, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]models.CameraDailyCrossCount, error) {
	foundActivities := []models.CameraDailyCrossCount{}
	result := tx.Gorm().
		Where(models.ColCameraDailyCrossCountCameraID+" = ?", cameraID).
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

func (tr *TenantRepository) CameraGroupDailyCrossCountsInRange(tx TenantTx, groupingID uint, startDate civil.Date, endDate civil.Date) ([]models.CameraDailyCrossCount, error) {
	if err := checkCameraGroupingExists(tx, groupingID); err != nil {
		return nil, err
	}

	cameraIDsInGroup := tx.Gorm().
		Model(&models.CameraCameraGrouping{}).
		Select(models.ColCameraCameraGroupingCameraID).
		Where(models.ColCameraCameraGroupingCameraGroupingID+" = ?", groupingID)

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
