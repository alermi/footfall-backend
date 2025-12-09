package storage

import (
	"context"
	"errors"
	"fmt"
	"go-listen/internal/models"
	"log/slog"
	"sync"

	"github.com/google/uuid"
)

type TenantManager struct {
	SecretsStorage            *SecretsStorage
	Tenants                   *Tenants
	SchemaManager             *SchemaManager
	tenantConnections         map[uuid.UUID]*TenantContext
	tenantConnectionsMapMutex sync.Mutex
	dsn                       string
}

func NewTenantManager(
	ctx context.Context,
	tenantManagementSchemaName string,
	dsn string,
	infisicalUrl string,
	machineClientId string,
	machineClientSecret string,
	infisicalEnvironment string,
	infisicalProjectId string,
) (*TenantManager, error) {
	schemaManager, err := NewSchemaManager(dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize the schema manager: %w", err)
	}

	secretsStorage, err := NewSecretsStorage(ctx, infisicalUrl, machineClientId, machineClientSecret, infisicalEnvironment, infisicalProjectId)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize the secrets storage: %w", err)
	}

	tenantManagementDB, err := NewTenantManagementDB(dsn, tenantManagementSchemaName)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize the tenant management db: %w", err)
	}

	return &TenantManager{
		SecretsStorage:            secretsStorage,
		Tenants:                   tenantManagementDB,
		SchemaManager:             schemaManager,
		tenantConnections:         make(map[uuid.UUID]*TenantContext),
		tenantConnectionsMapMutex: sync.Mutex{},
		dsn:                       dsn,
	}, nil
}

// TODO: If any of these operations fail, we should rollback the changes made so far.
func (t *TenantManager) InitializeTenant(tenantName string) (*models.Tenant, error) {
	tenant, err := t.Tenants.CreateTenant(tenantName)
	if err != nil {
		return nil, err
	}

	tenantId := tenant.ID

	err = t.SecretsStorage.CreateTenantFolder(tenantId)
	if err != nil {
		return nil, err
	}

	err = t.SchemaManager.createSchema(getSchemaNameFromTenantID(tenantId))
	if err != nil {
		return nil, err
	}
	tenantClient, err := t.AddTenantConnection(tenantId)
	if err != nil {
		return nil, err
	}

	//TODO: Find a better way to handle migrations
	// This is a temporary solution to ensure the tenant database is migrated.
	err = tenantClient.TenantDB.MigrateDB()
	if err != nil {
		return nil, err
	}

	return tenant, nil
}

func (t *TenantManager) ConnectToExistingTenants() {
	tenants, err := t.Tenants.GetAllTenants()
	if err != nil {
		slog.Error("Error on get all tenants", "error", err)
		panic(err)
	}
	slog.Debug("Tenants loaded", "tenants", tenants)
	for _, tenant := range tenants {
		id := tenant.ID
		_, err := t.AddTenantConnection(id)
		if err != nil {
			slog.Warn("Error on add tenant connection", "error", err)
			continue
		}
	}
}

func (t *TenantManager) CheckIfTenantSchemaExists(tenantId uuid.UUID) (bool, error) {
	schemaName := getSchemaNameFromTenantID(tenantId)
	return t.SchemaManager.CheckSchemaExists(schemaName)
}

func getSchemaNameFromTenantID(tenantID uuid.UUID) string {
	return "tenant_" + tenantID.String()
}

func (t *TenantManager) CreateTenantManagementSchema() error {
	// MAKE SURE that we are not taking user input and passing it to this function.
	// This function does not sanitize the schema name. It is the responsibility of the caller to sanitize the schema name.
	return t.SchemaManager.createSchema(t.Tenants.TenantManagementSchemaName)
}

func (t *TenantManager) CreateSchemaForTenant(tenantId uuid.UUID) error {
	schemaName := getSchemaNameFromTenantID(tenantId)
	// MAKE SURE that we are not taking user input and passing it to this function.
	// This function does not sanitize the schema name. It is the responsibility of the caller to sanitize the schema name.
	return t.SchemaManager.createSchema(schemaName)
}

func (t *TenantManager) GetAllTenantSchemas() ([]string, error) {
	schemas, err := t.SchemaManager.getAllSchemas()
	if err != nil {
		slog.Error("Error getting all schemas", "error", err)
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

func (t *TenantManager) GetTenantConnection(tenantID uuid.UUID) (*TenantContext, error) {
	if tenantID == uuid.Nil {
		return nil, errors.New("failed to get DB connection with empty tenantID")
	}
	t.tenantConnectionsMapMutex.Lock()
	defer t.tenantConnectionsMapMutex.Unlock()
	db, ok := t.tenantConnections[tenantID]
	if !ok {
		return nil, errors.New("db connection not found for tenantID: " + tenantID.String())
	}
	if db == nil {
		return nil, errors.New("db connection was nil for tenantID: " + tenantID.String())
	}
	return db, nil
}

func (t *TenantManager) GetAllTenantConnections() []*TenantContext {
	t.tenantConnectionsMapMutex.Lock()
	defer t.tenantConnectionsMapMutex.Unlock()
	tenantDBConnections := make([]*TenantContext, 0, len(t.tenantConnections))
	for _, db := range t.tenantConnections {
		if db != nil {
			tenantDBConnections = append(tenantDBConnections, db)
		}
	}
	return tenantDBConnections
}

func (t *TenantManager) AddTenantConnection(tenantID uuid.UUID) (*TenantContext, error) {
	if tenantID == uuid.Nil {
		return nil, errors.New("tried creating DB connection with empty tenantID")
	}
	t.tenantConnectionsMapMutex.Lock()
	defer t.tenantConnectionsMapMutex.Unlock()
	if t.tenantConnections[tenantID] != nil {
		return nil, errors.New("db connection already exists for tenantID: " + tenantID.String())
	}

	exists, err := t.CheckIfTenantSchemaExists(tenantID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf("schema not found for tenantID: %s", tenantID)
	}

	tenantDB, err := NewTenantDB(tenantID, t.dsn)
	if err != nil {
		slog.Error("Error creating tenant DB connection", "error", err)
		return nil, err
	}
	tenantSecretsStorage, err := NewTenantSecretsStorage(t.SecretsStorage, tenantID)
	if err != nil {
		slog.Error("Error creating tenant secrets storage", "error", err)
		return nil, err
	}
	tenantClient := &TenantContext{
		TenantDB:      tenantDB,
		TenantSecrets: tenantSecretsStorage,
		TenantId:      tenantID,
	}
	t.tenantConnections[tenantID] = tenantClient
	return tenantClient, nil
}

func (t *TenantManager) RemoveTenantConnection(tenantID uuid.UUID) error {
	if tenantID == uuid.Nil {
		return errors.New("tried removing DB connection with empty tenantID")
	}
	t.tenantConnectionsMapMutex.Lock()
	defer t.tenantConnectionsMapMutex.Unlock()
	if t.tenantConnections[tenantID] == nil {
		return errors.New("db connection not found for tenantID: " + tenantID.String())
	}
	//TODO: Consider if we need to free the gorm connection's underlying *sql.DB
	delete(t.tenantConnections, tenantID)
	return nil
}

// TODO: Consider if we need to free the gorm connection's underlying *sql.DB
func (t *TenantManager) RemoveAllTenantConnections() {
	t.tenantConnectionsMapMutex.Lock()
	defer t.tenantConnectionsMapMutex.Unlock()
	for key := range t.tenantConnections {
		delete(t.tenantConnections, key)
	}
}
