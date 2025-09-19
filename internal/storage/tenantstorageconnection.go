package storage

import (
	"go-listen/internal/models"
	"go-listen/internal/tenantmanager"
	"log"
	"time"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

type TenantStorageConnection struct {
	db             *gorm.DB
	secretsStorage *SecretsStorage
	TenantId       uuid.UUID
}

var _ tenantmanager.Migrator = (*TenantStorageConnection)(nil)

func NewTenantStorageConnection(tenantId uuid.UUID, dsn string, secretsStorage *SecretsStorage) (*TenantStorageConnection, error) {
	schemaName := getSchemaNameFromTenantID(tenantId)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		NamingStrategy: schema.NamingStrategy{
			TablePrefix:   schemaName + ".", // schema name
			SingularTable: true,
		},
	})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()

	if err != nil {
		return nil, err
	}
	//TODO: Revisit this number, now that we have a connection for each tenant/schema
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(50)
	//TODO: Figure out if the app dies after 5 minutes
	sqlDB.SetConnMaxLifetime(5 * time.Minute)

	return &TenantStorageConnection{
		db:             db,
		secretsStorage: secretsStorage,
		TenantId:       tenantId,
	}, nil
}

// TODO: Delete this
func (s *TenantStorageConnection) MigrateDB() error {
	log.Println("Migrating tenant schema...")
	err := s.db.AutoMigrate(
		&models.Camera{},
		&models.CameraDailyCrossCount{},
		&models.CameraGrouping{},
	)
	if err != nil {
		log.Printf("Error on migrate DB. Code: %v", err)
		return err
	}
	log.Println("Tenant schema migrated successfully.")
	return nil
}

func (s *TenantStorageConnection) InsertCameraGrouping(cameraGrouping *models.CameraGrouping) error {
	return s.db.Create(cameraGrouping).Error
}

func (s *TenantStorageConnection) InsertCamera(camera *models.Camera) error {
	return s.db.Create(camera).Error
}

func (s *TenantStorageConnection) GetCameraById(cameraId uint) (*models.Camera, error) {
	var camera models.Camera
	if err := s.db.Where("id = ?", cameraId).First(&camera).Error; err != nil {
		return nil, err
	}
	return &camera, nil
}

func (s *TenantStorageConnection) GetAllCameras() ([]*models.Camera, error) {
	var cameras []*models.Camera
	if err := s.db.Find(&cameras).Error; err != nil {
		return nil, err
	}
	return cameras, nil
}

func (s *TenantStorageConnection) GetAllCameraGroups() ([]models.CameraGrouping, error) {
	var cameraGroupings []models.CameraGrouping
	if err := s.db.Preload("Cameras").Find(&cameraGroupings).Error; err != nil {
		return nil, err
	}
	return cameraGroupings, nil
}

func (s *TenantStorageConnection) InsertCameraDailyCrossCount(data *models.CameraDailyCrossCount) error {
	return s.db.Create(data).Error

}

// TODO: Reconsider the batch size. Is it even necessary?
func (s *TenantStorageConnection) InsertCameraDailyCrossCounts(data []*models.CameraDailyCrossCount) error {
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
	return s.db.CreateInBatches(filtered, 100).Error
}

// End date exclusive, start date inclusive
// TODO: Probably change to a pointer array or pointer to an array (return type)
func (s *TenantStorageConnection) GetCameraDailyCrossCountsInRange(camera *models.Camera, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]models.CameraDailyCrossCount, error) {
	foundActivities := []models.CameraDailyCrossCount{}
	result := s.db.Where(&models.CameraDailyCrossCount{
		CameraId: camera.ID,
		// Date:          date,
		CrossType:     crossType,
		DetectionType: detectionType,
	}).Where("date >= ?", startDate).Where("date < ?", endDate).Order("date").Find(&foundActivities)
	if result.Error != nil {
		return nil, result.Error
	}
	//TODO: Delete
	// log.Println(foundActivities)
	return foundActivities, nil
}

func (s *TenantStorageConnection) GetAllCameraDailyCrossCountsInRange(startDate civil.Date, endDate civil.Date) ([]models.CameraDailyCrossCount, error) {
	foundActivities := []models.CameraDailyCrossCount{}
	result := s.db.
		Preload("Camera").
		Preload("Camera.CameraGrouping").
		Where("date >= ?", startDate).
		Where("date < ?", endDate).
		Order("date").
		Find(&foundActivities)
	if result.Error != nil {
		return nil, result.Error
	}
	//TODO: Delete
	// log.Println(foundActivities)
	return foundActivities, nil
}

func (s *TenantStorageConnection) StoreCameraCredentials(p2pId, username, password string) error {
	path := "/" + s.TenantId.String() + CAMERA_CREDENTIALS_FOLDER_PATH
	err := s.secretsStorage.createSecretFolder(p2pId, path)
	if err != nil {
		return err
	}

	//TODO: Check what happens if this already exists
	if err := s.secretsStorage.createSecret("username", username, path+p2pId); err != nil {
		return err
	}
	if err := s.secretsStorage.createSecret("password", password, path+p2pId); err != nil {
		return err
	}
	return nil
}

func (s *TenantStorageConnection) GetCameraCredentials(p2pId string) (string, string, error) {
	path := "/" + s.TenantId.String() + CAMERA_CREDENTIALS_FOLDER_PATH
	username, err := s.secretsStorage.getSecret("username", path+p2pId)
	if err != nil {
		return "", "", err
	}
	password, err := s.secretsStorage.getSecret("password", path+p2pId)
	if err != nil {
		return "", "", err
	}
	return username, password, nil
}
