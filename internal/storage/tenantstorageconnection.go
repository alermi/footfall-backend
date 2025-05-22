package storage

import (
	"go-listen/internal/tenantmodels"
	"log"
	"time"

	"cloud.google.com/go/civil"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

type TenantStorageConnection struct {
	db *gorm.DB
}

func NewTenantStorageConnection(tenantId string, dsn string) (*TenantStorageConnection, error) {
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
		db: db,
	}, nil
}

// TODO: Delete this
func (s *TenantStorageConnection) MigrateDB() error {
	log.Println("Migrating database...")
	err := s.db.AutoMigrate(
		&tenantmodels.Camera{},
		&tenantmodels.CameraDailyCrossCount{},
		&tenantmodels.CameraGrouping{},
	)
	if err != nil {
		log.Println("Error on migrate DB. Code: %v", err)
		return err
	}
	log.Println("Database migrated successfully.")
	return nil
}

func (s *TenantStorageConnection) InsertCameraGrouping(cameraGrouping *tenantmodels.CameraGrouping) error {
	return s.db.Create(cameraGrouping).Error
}

func (s *TenantStorageConnection) InsertCamera(camera *tenantmodels.Camera) error {
	return s.db.Create(camera).Error
}

func (s *TenantStorageConnection) GetAllCameras() ([]*tenantmodels.Camera, error) {
	var cameras []*tenantmodels.Camera
	if err := s.db.Find(&cameras).Error; err != nil {
		return nil, err
	}
	return cameras, nil
}

func (s *TenantStorageConnection) InsertCameraDailyCrossCount(data *tenantmodels.CameraDailyCrossCount) error {
	return s.db.Create(data).Error

}

// TODO: Reconsider the batch size. Is it even necessary?
func (s *TenantStorageConnection) InsertCameraDailyCrossCounts(data []*tenantmodels.CameraDailyCrossCount) error {
	return s.db.CreateInBatches(data, 100).Error
}

// End date exclusive, start date inclusive
// TODO: Probably change to a pointer array or pointer to an array (return type)
func (s *TenantStorageConnection) GetCameraDailyCrossCountsInRange(camera *tenantmodels.Camera, startDate civil.Date, endDate civil.Date, crossType string, detectionType string) ([]tenantmodels.CameraDailyCrossCount, error) {
	foundActivities := []tenantmodels.CameraDailyCrossCount{}
	result := s.db.Where(&tenantmodels.CameraDailyCrossCount{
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

func (s *TenantStorageConnection) GetAllCameraDailyCrossCountsInRange(startDate civil.Date, endDate civil.Date) ([]tenantmodels.CameraDailyCrossCount, error) {
	foundActivities := []tenantmodels.CameraDailyCrossCount{}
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
