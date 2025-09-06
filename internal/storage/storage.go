package storage

import (
	"errors"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"

	"go-listen/internal/models"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

// TODO: Probably add context and timeout to all these functions that call the db or infisical
type Storage struct {
	baseDBConnection            *gorm.DB
	baseSchemaName              string
	tenantDBConnectionsMap      map[uuid.UUID]*TenantStorageConnection
	tenantDBConnectionsMapMutex sync.Mutex
	SecretsStorage              *SecretsStorage
	//TODO: Probably also separate the secrets by tenant. Can do it by the inifiscalProjectId
}

func NewStorage(baseSchemaName string) (*Storage, error) {
	infisicalUrl, _ := os.LookupEnv("INFISICAL_URL")
	machineClientId, _ := os.LookupEnv("INFISICAL_MACHINE_CLIENT_ID")
	machineClientSecret, _ := os.LookupEnv("INFISICAL_MACHINE_CLIENT_SECRET")
	infisicalEnvironment, _ := os.LookupEnv("INFISICAL_ENVIRONMENT")
	infisicalProjectId, _ := os.LookupEnv("INFISICAL_PROJECT_ID")
	dsn, _ := os.LookupEnv("GORM_DSN")
	//TODO: Delete
	log.Println("Connecting to database with DSN:", dsn)
	baseDBConnection, err := connectBaseDB(dsn, baseSchemaName)

	//TODO: Find a better wayy to create the initial schema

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
		baseDBConnection:            baseDBConnection,
		baseSchemaName:              baseSchemaName,
		tenantDBConnectionsMap:      make(map[uuid.UUID]*TenantStorageConnection), //TODO: Initialize tenantDBConnection with connections for each tenant
		tenantDBConnectionsMapMutex: sync.Mutex{},
		SecretsStorage:              secretsStorage,
	}, nil
}

func connectBaseDB(dsn string, baseSchemaName string) (*gorm.DB, error) {

	// First connect to database without schema specification
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		NamingStrategy: schema.NamingStrategy{
			TablePrefix:   baseSchemaName + ".", // schema name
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
	//TODO: Revisit this number, now that we have a connection for each tenant/schema
	sqlDB.SetMaxOpenConns(100)
	//TODO: Figure out if the app dies after 5 minutes
	sqlDB.SetConnMaxLifetime(1 * time.Hour)

	return db, nil
}

func (s *Storage) CheckSchemaExists(schemaName string) (bool, error) {
	var exists bool
	err := s.baseDBConnection.Raw(`SELECT EXISTS(SELECT 1 FROM information_schema.schemata WHERE schema_name = ?)`, schemaName).Scan(&exists).Error
	if err != nil {
		log.Println("Error checking schema existence:", err)
		return false, err
	}
	return exists, nil
}

func (s *Storage) CheckIfTenantSchemaExists(tenantId uuid.UUID) (bool, error) {
	schemaName := getSchemaNameFromTenantID(tenantId)
	return s.CheckSchemaExists(schemaName)
}

func getSchemaNameFromTenantID(tenantID uuid.UUID) string {
	return "tenant_" + tenantID.String()
}

func (s *Storage) CreateBaseSchema() error {
	// MAKE SURE that we are not taking user input and passing it to this function.
	// This function does not sanitize the schema name. It is the responsibility of the caller to sanitize the schema name.
	return s.createSchema(s.baseSchemaName)
}

func (s *Storage) CreateSchemaForTenant(tenantId uuid.UUID) error {
	schemaName := getSchemaNameFromTenantID(tenantId)
	// MAKE SURE that we are not taking user input and passing it to this function.
	// This function does not sanitize the schema name. It is the responsibility of the caller to sanitize the schema name.
	return s.createSchema(schemaName)
}

// This function does not sanitize the schema name. It is the responsibility of the caller to sanitize the schema name.
func (s *Storage) createSchema(schemaName string) error {
	// Check if the schema already exists
	exists, err := s.CheckSchemaExists(schemaName)
	if err != nil {
		log.Println("Error checking schema existence:", err)
		return err
	}
	if exists {
		log.Printf("Schema %s already exists, skipping creation.\n", schemaName)
		return errors.New("Cannot create schema: already exists")
	}
	// Create the schema
	log.Println("Creating schema:", schemaName)
	//TODO: Make sure this is sanitized
	if err := s.baseDBConnection.Exec(fmt.Sprintf(`CREATE SCHEMA IF NOT EXISTS "%s"`, schemaName)).Error; err != nil {
		log.Println("Failed to create schema:", err)
		return err
	}
	return nil
}

// TODO: Delete this. Do not use in production. Remove the connection and the clerk tenant instead so that data won't be fetched
func (s *Storage) DeleteSchema(schemaName string) error {
	// Check if the schema already exists
	exists, err := s.CheckSchemaExists(schemaName)
	if err != nil {
		log.Println("Error checking schema existence:", err)
		return err
	}
	if !exists {
		log.Printf("Schema %s does not exist, skipping deletion.\n", schemaName)
		return errors.New("Schema does not exist")
	}
	//TODO: Make sure this is sanitized
	if err := s.baseDBConnection.Exec(fmt.Sprintf(`DROP SCHEMA IF EXISTS "%s" CASCADE`, schemaName)).Error; err != nil {
		log.Println("Failed to drop schema:", err)
		return err
	}
	return nil
}

func (s *Storage) getAllSchemas() ([]string, error) {
	var schemas []string
	if err := s.baseDBConnection.Raw(`SELECT schema_name FROM information_schema.schemata WHERE schema_name NOT IN ('pg_catalog', 'information_schema', 'pg_toast')`).Scan(&schemas).Error; err != nil {
		log.Println("Error getting all schemas:", err)
		return nil, err
	}
	return schemas, nil
}

func (s *Storage) GetAllTenantSchemas() ([]string, error) {
	schemas, err := s.getAllSchemas()
	if err != nil {
		log.Println("Error getting all schemas:", err)
		return nil, err
	}
	tenantSchemas := make([]string, 0)
	for _, schema := range schemas {
		if len(schema) > len("tenant_") && schema[:len("tenant_")] == "tenant_" {
			tenantSchemas = append(tenantSchemas, schema)
		}
	}
	return tenantSchemas, nil
}

func (s *Storage) CreateTenant(name string) (*models.Tenant, error) {
	tenant := &models.Tenant{Name: name}
	if err := s.baseDBConnection.Create(tenant).Error; err != nil {
		log.Println("Error creating tenant:", err)
		return nil, err
	}
	return tenant, nil
}

func (s *Storage) GetAllTenants() ([]models.Tenant, error) {
	var tenants []models.Tenant
	if err := s.baseDBConnection.Find(&tenants).Error; err != nil {
		log.Println("Error getting all tenant IDs:", err)
		return nil, err
	}
	return tenants, nil
}

func (s *Storage) SetClerkOrgID(tenantID uuid.UUID, clerkOrgID string) error {
	if tenantID == uuid.Nil {
		return errors.New("Tried setting Clerk Org ID with empty tenantID")
	}
	if clerkOrgID == "" {
		return errors.New("Tried setting Clerk Org ID with empty Clerk Org ID")
	}
	if err := s.baseDBConnection.Model(&models.Tenant{}).Where("id = ?", tenantID).Update("clerk_organization_id", clerkOrgID).Error; err != nil {
		log.Println("Error setting Clerk Org ID:", err)
		return err
	}
	return nil
}

// TODO: Try to make this more efficient. Maybe hold it in memory and update it when a new tenant is created
func (s *Storage) GetTenantIDByClerkOrgID(clerkOrgID string) (string, error) {
	var tenant models.Tenant
	if err := s.baseDBConnection.Where("clerk_organization_id = ?", clerkOrgID).First(&tenant).Error; err != nil {
		log.Println("Error getting tenant ID by Clerk Org ID:", err)
		return "", err
	}
	return tenant.ID.String(), nil
}

func (s *Storage) GetClerkOrgIdByTenantID(tenantID uuid.UUID) (string, error) {
	if tenantID == uuid.Nil {
		return "", errors.New("Tried getting Clerk Org ID with empty tenantID")
	}
	var tenant models.Tenant
	if err := s.baseDBConnection.Where("id = ?", tenantID).First(&tenant).Error; err != nil {
		log.Println("Error getting Clerk Org ID by Tenant ID:", err)
		return "", err
	}
	return *tenant.ClerkOrganizationId, nil
}

func (s *Storage) GetTenantByClerkOrgID(clerkOrgID string) (*models.Tenant, error) {
	if clerkOrgID == "" {
		return nil, errors.New("Tried getting tenant with empty Clerk Org ID")
	}
	var tenant models.Tenant
	if err := s.baseDBConnection.Where("clerk_organization_id = ?", clerkOrgID).First(&tenant).Error; err != nil {
		log.Println("Error getting tenant by Clerk Org ID:", err)
		return nil, err
	}
	return &tenant, nil
}

func (s *Storage) GetTenantConnection(tenantID uuid.UUID) (*TenantStorageConnection, error) {
	if tenantID == uuid.Nil {
		return nil, errors.New("Tried getting DB connection with empty tenantID")
	}
	s.tenantDBConnectionsMapMutex.Lock()
	defer s.tenantDBConnectionsMapMutex.Unlock()
	db, ok := s.tenantDBConnectionsMap[tenantID]
	if !ok {
		return nil, errors.New("DB connection not found for tenantID: " + tenantID.String())
	}
	if db == nil {
		return nil, errors.New("DB connection was nil for tenantID: " + tenantID.String())
	}
	return db, nil
}

func (s *Storage) GetAllTenantConnections() []*TenantStorageConnection {
	s.tenantDBConnectionsMapMutex.Lock()
	defer s.tenantDBConnectionsMapMutex.Unlock()
	tenantDBConnections := make([]*TenantStorageConnection, 0, len(s.tenantDBConnectionsMap))
	for _, db := range s.tenantDBConnectionsMap {
		if db != nil {
			tenantDBConnections = append(tenantDBConnections, db)
		}
	}
	return tenantDBConnections
}

func (s *Storage) AddTenantConnection(tenantID uuid.UUID) (*TenantStorageConnection, error) {
	if tenantID == uuid.Nil {
		return nil, errors.New("Tried creating DB connection with empty tenantID")
	}
	s.tenantDBConnectionsMapMutex.Lock()
	defer s.tenantDBConnectionsMapMutex.Unlock()
	if s.tenantDBConnectionsMap[tenantID] != nil {
		return nil, errors.New("DB connection already exists for tenantID: " + tenantID.String())
	}

	exists, err := s.CheckIfTenantSchemaExists(tenantID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf("Schema not found for tenantID: %s", tenantID)
	}
	dsn, exists := os.LookupEnv("GORM_DSN")
	if !exists {
		return nil, errors.New("DSN not found in environment variables")
	}

	tenantDBConnection, err := NewTenantStorageConnection(tenantID, dsn, s.SecretsStorage)
	if err != nil {
		log.Println("Error creating tenant DB connection:", err)
		return nil, err
	}
	s.tenantDBConnectionsMap[tenantID] = tenantDBConnection
	return tenantDBConnection, nil
}

func (s *Storage) RemoveTenantConnection(tenantID uuid.UUID) error {
	if tenantID == uuid.Nil {
		return errors.New("Tried removing DB connection with empty tenantID")
	}
	s.tenantDBConnectionsMapMutex.Lock()
	defer s.tenantDBConnectionsMapMutex.Unlock()
	if s.tenantDBConnectionsMap[tenantID] == nil {
		return errors.New("DB connection not found for tenantID: " + tenantID.String())
	}
	delete(s.tenantDBConnectionsMap, tenantID)
	return nil
}

// TODO: Consider if we need to free the gorm connection
func (s *Storage) RemoveAllTenantConnections() {
	s.tenantDBConnectionsMapMutex.Lock()
	defer s.tenantDBConnectionsMapMutex.Unlock()
	for key := range s.tenantDBConnectionsMap {
		delete(s.tenantDBConnectionsMap, key)
	}
}

// TODO: Get rid of auto migrate
func (s *Storage) MigrateBaseSchema() error {
	log.Println("Migrating base schema...")
	return s.baseDBConnection.AutoMigrate(
		models.Tenant{},
	)
}

// // TODO: Delete
// func (s *Storage) MigrateConnectedTenantSchemas() {
// 	//TODO: Probably don't migrate the connection map. Not likely to have a connection map at the time of migration as the app wouldnt be running.
// 	s.tenantDBConnectionsMapMutex.Lock()
// 	defer s.tenantDBConnectionsMapMutex.Unlock()

// 	for _, tenantDBConnection := range s.tenantDBConnectionsMap {
// 		err := tenantDBConnection.MigrateDB()
// 		if err != nil {
// 			log.Panic("Error on migrate DB. Code: %v", err)
// 		}
// 	}
// 	log.Println("Database migrated successfully.")
// }
