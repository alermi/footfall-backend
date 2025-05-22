package storage

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"go-listen/internal/tenantmodels"

	"cloud.google.com/go/civil"
	infisical "github.com/infisical/go-sdk"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

const CAMERA_CREDENTIALS_FOLDER_PATH = "/cameraCredentials/"

// TODO: Probably add context and timeout to all these functions that call the db or infisical
type Storage struct {
	baseDBConnection         *gorm.DB
	orgDBConnectionsMap      map[string]*OrgStorageConnection
	orgDBConnectionsMapMutex sync.Mutex
	SecretsStorage           *SecretsStorage
	//TODO: Probably also separate the secrets by org. Can do it by the inifiscalProjectId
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
	baseDBConnection, err := connectDB(dsn)
	if err != nil {
		log.Println("Failed to connect to the database")
		return nil, err
	}
	log.Println("Connected to database successfully")

	secretsStorage, err := NewSecretsStorage(infisicalUrl, machineClientId, machineClientSecret, infisicalEnvironment, infisicalProjectId)
	if err != nil {
		log.Println("Failed to connect to Infisical")
		return nil, err
	}
	return &Storage{
		baseDBConnection:         baseDBConnection,
		orgDBConnectionsMap:      make(map[string]*OrgStorageConnection), //TODO: Initialize orgDBConnections with connections for each org
		orgDBConnectionsMapMutex: sync.Mutex{},
		SecretsStorage:           secretsStorage,
	}, nil
}

func connectDB(dsn string) (*gorm.DB, error) {
	// First connect to database without schema specification
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		NamingStrategy: schema.NamingStrategy{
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

	//TODO: Reconsider these values
	sqlDB.SetMaxIdleConns(10)
	//TODO: Revisit this number, now that we have a connection for each org/schema
	sqlDB.SetMaxOpenConns(100)
	//TODO: Figure out if the app dies after 5 minutes
	sqlDB.SetConnMaxLifetime(5 * time.Minute)

	return db, nil
}

func (s *Storage) checkSchemaExists(schemaName string) (bool, error) {
	var exists bool
	err := s.baseDBConnection.Raw(`SELECT EXISTS(SELECT 1 FROM information_schema.schemata WHERE schema_name = ?)`, schemaName).Scan(&exists).Error
	if err != nil {
		log.Println("Error checking schema existence:", err)
		return false, err
	}
	return exists, nil
}
func (s *Storage) CreateSchema(schemaName string) error {
	// Check if the schema already exists
	exists, err := s.checkSchemaExists(schemaName)
	if err != nil {
		log.Println("Error checking schema existence:", err)
		return err
	}
	if exists {
		log.Printf("Schema %s already exists, skipping creation.\n", schemaName)
		return errors.New("Schema already exists")
	}
	// Create the schema
	log.Println("Creating schema:", schemaName)
	if err := s.baseDBConnection.Exec(`CREATE SCHEMA IF NOT EXISTS "` + schemaName + `"`).Error; err != nil {
		log.Println("Failed to create schema:", err)
		return err
	}
	return nil
}

// TODO: Delete this. Do not use in production. Remove the connection and the clerk org instead so that data won't be fetched
func (s *Storage) DeleteSchema(schemaName string) error {
	// Check if the schema already exists
	exists, err := s.checkSchemaExists(schemaName)
	if err != nil {
		log.Println("Error checking schema existence:", err)
		return err
	}
	if !exists {
		log.Printf("Schema %s does not exist, skipping deletion.\n", schemaName)
		return errors.New("Schema does not exist")
	}
	// Create the schema
	if err := s.baseDBConnection.Exec(fmt.Sprintf(`DROP SCHEMA IF EXISTS "%s" CASCADE`, schemaName)).Error; err != nil {
		log.Println("Failed to create schema:", err)
		return err
	}
	return nil
}

func (s *Storage) GetOrgConnection(orgID string) (*OrgStorageConnection, error) {
	if orgID == "" {
		return nil, errors.New("Tried getting DB connection with empty orgID")
	}
	s.orgDBConnectionsMapMutex.Lock()
	defer s.orgDBConnectionsMapMutex.Unlock()
	db, ok := s.orgDBConnectionsMap[orgID]
	if !ok {
		return nil, errors.New("DB connection not found for orgID: " + orgID)
	}
	if db == nil {
		return nil, errors.New("DB connection was nil for orgID: " + orgID)
	}
	return db, nil
}

func (s *Storage) GetAllOrgConnections() []*OrgStorageConnection {
	s.orgDBConnectionsMapMutex.Lock()
	defer s.orgDBConnectionsMapMutex.Unlock()
	orgDBConnections := make([]*OrgStorageConnection, 0, len(s.orgDBConnectionsMap))
	for _, db := range s.orgDBConnectionsMap {
		if db != nil {
			orgDBConnections = append(orgDBConnections, db)
		}
	}
	return orgDBConnections
}

func (s *Storage) AddOrgConnection(orgID string) (*OrgStorageConnection, error) {
	if orgID == "" {
		return nil, errors.New("Tried creating DB connection with empty orgID")
	}
	s.orgDBConnectionsMapMutex.Lock()
	defer s.orgDBConnectionsMapMutex.Unlock()
	if s.orgDBConnectionsMap[orgID] != nil {
		return nil, errors.New("DB connection already exists for orgID: " + orgID)
	}

	exists, err := s.checkSchemaExists(orgID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, errors.New("Schema %s not found: " + orgID)
	}
	dsn, exists := os.LookupEnv("GORM_DSN")
	if !exists {
		return nil, errors.New("DSN not found in environment variables")
	}

	orgDBConnection, err := NewOrgStorageConnection(orgID, dsn)
	if err != nil {
		log.Println("Error creating org DB connection:", err)
		return nil, err
	}
	s.orgDBConnectionsMap[orgID] = orgDBConnection
	return orgDBConnection, nil
}

func (s *Storage) RemoveOrgConnection(orgID string) error {
	if orgID == "" {
		return errors.New("Tried removing DB connection with empty orgID")
	}
	s.orgDBConnectionsMapMutex.Lock()
	defer s.orgDBConnectionsMapMutex.Unlock()
	if s.orgDBConnectionsMap[orgID] == nil {
		return errors.New("DB connection not found for orgID: " + orgID)
	}
	delete(s.orgDBConnectionsMap, orgID)
	return nil
}

// TODO: Consider if we need to free the gorm connection
func (s *Storage) RemoveAllOrgConnections() {
	s.orgDBConnectionsMapMutex.Lock()
	defer s.orgDBConnectionsMapMutex.Unlock()
	for key := range s.orgDBConnectionsMap {
		delete(s.orgDBConnectionsMap, key)
	}
}

// TODO: Get rid of auto migrate
func (s *Storage) MigrateDB() {
	log.Println("Migrating database...")
	for _, orgDBConnection := range s.orgDBConnectionsMap {
		err := orgDBConnection.MigrateDB()
		if err != nil {
			log.Panic("Error on migrate DB. Code: %v", err)
		}
	}
	log.Println("Database migrated successfully.")
}

type OrgStorageConnection struct {
	db *gorm.DB
}

func NewOrgStorageConnection(schemaName string, dsn string) (*OrgStorageConnection, error) {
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
	//TODO: Revisit this number, now that we have a connection for each org/schema
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(50)
	//TODO: Figure out if the app dies after 5 minutes
	sqlDB.SetConnMaxLifetime(5 * time.Minute)

	return &OrgStorageConnection{
		db: db,
	}, nil
}

// TODO: Delete this
func (s *OrgStorageConnection) MigrateDB() error {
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

func (s *OrgStorageConnection) InsertCameraGrouping(cameraGrouping *tenantmodels.CameraGrouping) error {
	return s.db.Create(cameraGrouping).Error
}

func (s *OrgStorageConnection) InsertCamera(camera *tenantmodels.Camera) error {
	return s.db.Create(camera).Error
}

func (s *OrgStorageConnection) GetAllCameras() ([]*tenantmodels.Camera, error) {
	var cameras []*tenantmodels.Camera
	if err := s.db.Find(&cameras).Error; err != nil {
		return nil, err
	}
	return cameras, nil
}

func (s *OrgStorageConnection) InsertCameraDailyCrossCount(data *tenantmodels.CameraDailyCrossCount) error {
	return s.db.Create(data).Error

}

// TODO: Reconsider the batch size. Is it even necessary?
func (s *OrgStorageConnection) InsertCameraDailyCrossCounts(data []*tenantmodels.CameraDailyCrossCount) error {
	return s.db.CreateInBatches(data, 100).Error
}

// End date exclusive, start date inclusive
// TODO: Probably change to a pointer array or pointer to an array (return type)
func (s *OrgStorageConnection) GetCameraDailyCrossCountsInRange(camera *tenantmodels.Camera, startDate civil.Date, endDate civil.Date, crossType string, detectionType string) ([]tenantmodels.CameraDailyCrossCount, error) {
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

func (s *OrgStorageConnection) GetAllCameraDailyCrossCountsInRange(startDate civil.Date, endDate civil.Date) ([]tenantmodels.CameraDailyCrossCount, error) {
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

type SecretsStorage struct {
	infisicalClient      infisical.InfisicalClientInterface
	infisicalEnvironment string
	infisicalProjectId   string
	infisicalUrl         string
	infisicalClientId    string
	infisicalMutex       sync.Mutex
}

func NewSecretsStorage(infisicalUrl, machineClientId, machineClientSecret, infisicalEnvironment, infisicalProjectId string) (*SecretsStorage, error) {
	client := connectVault(infisicalUrl, machineClientId, machineClientSecret)
	return &SecretsStorage{
		infisicalClient:      client,
		infisicalEnvironment: infisicalEnvironment,
		infisicalProjectId:   infisicalProjectId,
		infisicalUrl:         infisicalUrl,
		infisicalClientId:    machineClientId,
	}, nil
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

// TODO: Get rid of this clear!
func (s *SecretsStorage) ClearCameraCredentials() error {
	//TODO: Separate the vault into orgs as well
	_, err := s.infisicalClient.Folders().Delete(infisical.DeleteFolderOptions{
		FolderName:  "cameraCredentials",
		ProjectID:   s.infisicalProjectId,
		Environment: s.infisicalEnvironment,
		Path:        "/",
	})
	return err
}

//TODO: Find out if we need to close the client

func (s *SecretsStorage) createSecret(key, value, path string) error {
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

func (s *SecretsStorage) createSecretFolder(name string, path string) {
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

func (s *SecretsStorage) getSecret(key, path string) (string, error) {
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

func (s *SecretsStorage) StoreCameraCredentials(p2pId, username, password string) error {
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

func (s *SecretsStorage) GetCameraCredentials(p2pId string) (string, string, error) {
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
