package storage

import (
	"context"
	"errors"
	"log"
	"os"
	"sync"
	"time"

	"go-listen/internal/models"

	"cloud.google.com/go/civil"
	infisical "github.com/infisical/go-sdk"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const CAMERA_CREDENTIALS_FOLDER_PATH = "/cameraCredentials/"

// TODO: Probably add context and timeout to all these functions that call the db or infisical
type Storage struct {
	db                   *gorm.DB
	infisicalClient      infisical.InfisicalClientInterface
	infisicalEnvironment string
	infisicalProjectId   string
	infisicalUrl         string
	infisicalClientId    string
	infisicalMutex       sync.Mutex
}

func NewStorage() (*Storage, error) {
	infisicalUrl, _ := os.LookupEnv("INFISICAL_URL")
	machineClientId, _ := os.LookupEnv("INFISICAL_MACHINE_CLIENT_ID")
	machineClientSecret, _ := os.LookupEnv("INFISICAL_MACHINE_CLIENT_SECRET")
	infisicalEnvironment, _ := os.LookupEnv("INFISICAL_ENVIRONMENT")
	infisicalProjectId, _ := os.LookupEnv("INFISICAL_PROJECT_ID")
	dsn, _ := os.LookupEnv("GORM_DSN")
	//TODO: Delete
	log.Println("Connecting to database with DSN:", dsn)
	db, err := connectDB(dsn)
	if err != nil {
		log.Println("Failed to connect to the database")
		return nil, err
	}
	log.Println("Connected to database successfully")
	client := connectVault(infisicalUrl, machineClientId, machineClientSecret)

	// TODO: Move to constructor

	return &Storage{
		db:                   db,
		infisicalClient:      client,
		infisicalEnvironment: infisicalEnvironment,
		infisicalProjectId:   infisicalProjectId,
		infisicalUrl:         infisicalUrl,
		infisicalClientId:    machineClientId,
	}, nil
}

func connectDB(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}

	//TODO: Reconsider these values
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(50)
	sqlDB.SetConnMaxLifetime(5 * time.Minute)

	return db, nil
}

// TODO: Get rid of auto migrate
func (s *Storage) MigrateDB() {
	log.Println("Migrating database...")
	err := s.db.AutoMigrate(
		&models.Camera{},
		&models.CameraDailyCrossCount{},
		&models.CameraGrouping{},
	)
	if err != nil {
		log.Panic("Error on migrate DB. Code: %v", err)
	}
	log.Println("Database migrated successfully.")
}

// TODO: Get rid of this clear!
func (s *Storage) ClearDB() {
	s.db.Delete(&models.Camera{}, "deleted_at IS NULL")
	s.db.Delete(&models.CameraDailyCrossCount{}, "deleted_at IS NULL")
	s.db.Delete(&models.CameraGrouping{}, "deleted_at IS NULL")
}

func (s *Storage) InsertCameraGrouping(cameraGrouping *models.CameraGrouping) error {
	return s.db.Create(cameraGrouping).Error
}

func (s *Storage) InsertCamera(camera *models.Camera) error {
	return s.db.Create(camera).Error
}

func (s *Storage) GetAllCameras() ([]*models.Camera, error) {
	var cameras []*models.Camera
	if err := s.db.Find(&cameras).Error; err != nil {
		return nil, err
	}
	return cameras, nil
}

func (s *Storage) InsertCameraDailyCrossCount(data *models.CameraDailyCrossCount) error {
	return s.db.Create(data).Error

}

// TODO: Reconsider the batch size. Is it even necessary?
func (s *Storage) InsertCameraDailyCrossCounts(data []*models.CameraDailyCrossCount) error {
	return s.db.CreateInBatches(data, 100).Error
}

// End date exclusive, start date inclusive
func (s *Storage) GetCameraDailyCrossCountsInRange(camera *models.Camera, startDate civil.Date, endDate civil.Date, crossType string, detectionType string) ([]models.CameraDailyCrossCount, error) {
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
	log.Println(foundActivities)
	return foundActivities, nil
}

func (s *Storage) GetOrgCameraDailyCrossCountsInRange(orgId string, startDate civil.Date, endDate civil.Date) ([]models.CameraDailyCrossCount, error) {
	if orgId == "" {
		log.Println("OrgId is empty")
		return nil, errors.New("Tried getting activities with empty orgId")
	}
	foundActivities := []models.CameraDailyCrossCount{}

	//TODO: Select for only the columns we need
	result := s.db.
		Preload("Camera").
		Preload("Camera.CameraGrouping").
		Joins("JOIN cameras ON camera_daily_cross_counts.camera_id = cameras.id").
		Joins("JOIN camera_groupings ON cameras.camera_grouping_id = camera_groupings.id").
		Where("camera_groupings.clerk_organization_id = ?", orgId).
		Where("date >= ?", startDate).Where("date < ?", endDate).Order("date").Find(&foundActivities).
		Find(&foundActivities)
	if result.Error != nil {
		return nil, result.Error
	}

	return foundActivities, nil
}

// TODO: Get rid of this clear!
func (s *Storage) ClearCameraCredentials() error {
	_, err := s.infisicalClient.Folders().Delete(infisical.DeleteFolderOptions{
		FolderName:  "cameraCredentials",
		ProjectID:   s.infisicalProjectId,
		Environment: s.infisicalEnvironment,
		Path:        "/",
	})
	return err
}

func connectVault(siteUrl, clientId, clientSecret string) infisical.InfisicalClientInterface {
	client := infisical.NewInfisicalClient(context.Background(), infisical.Config{
		SiteUrl: siteUrl,
	})

	_, err := client.Auth().UniversalAuthLogin(clientId, clientSecret)

	if err != nil {
		log.Printf("Authentication failed: %v", err)
		os.Exit(1)
	}

	return client
}

//TODO: Find out if we need to close the client

func (s *Storage) createSecret(key, value, path string) error {
	s.infisicalMutex.Lock()
	defer s.infisicalMutex.Unlock()
	_, err := s.infisicalClient.Secrets().Create(infisical.CreateSecretOptions{
		SecretKey:   key,
		SecretValue: value,
		Environment: s.infisicalEnvironment,
		ProjectID:   s.infisicalProjectId,
		SecretPath:  path,
	})
	return err
}

func (s *Storage) createSecretFolder(name string, path string) {
	s.infisicalMutex.Lock()
	defer s.infisicalMutex.Unlock()

	//TODO: Check what happens if this already exists
	s.infisicalClient.Folders().Create(infisical.CreateFolderOptions{
		Name:        name,
		Path:        CAMERA_CREDENTIALS_FOLDER_PATH,
		Environment: s.infisicalEnvironment,
		ProjectID:   s.infisicalProjectId,
	})
}

func (s *Storage) getSecret(key, path string) (string, error) {
	s.infisicalMutex.Lock()
	defer s.infisicalMutex.Unlock()
	secret, err := s.infisicalClient.Secrets().Retrieve(infisical.RetrieveSecretOptions{
		SecretKey:   key,
		Environment: s.infisicalEnvironment,
		ProjectID:   s.infisicalProjectId,
		SecretPath:  path,
	})
	if err != nil {
		return "", err
	}
	return secret.SecretValue, nil
}

func (s *Storage) StoreCameraCredentials(p2pId, username, password string) error {
	s.createSecretFolder(p2pId, CAMERA_CREDENTIALS_FOLDER_PATH)

	//TODO: Check what happens if this already exists
	if err := s.createSecret("username", username, CAMERA_CREDENTIALS_FOLDER_PATH+p2pId); err != nil {
		return err
	}
	if err := s.createSecret("password", password, CAMERA_CREDENTIALS_FOLDER_PATH+p2pId); err != nil {
		return err
	}
	return nil
}

func (s *Storage) GetCameraCredentials(p2pId string) (string, string, error) {
	username, err := s.getSecret("username", CAMERA_CREDENTIALS_FOLDER_PATH+p2pId)
	if err != nil {
		return "", "", err
	}
	password, err := s.getSecret("password", CAMERA_CREDENTIALS_FOLDER_PATH+p2pId)
	if err != nil {
		return "", "", err
	}
	return username, password, nil
}
