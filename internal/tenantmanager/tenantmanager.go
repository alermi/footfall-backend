package tenantmanager

import (
	"go-listen/internal/models"
	"log"

	"github.com/google/uuid"
)

type Migrator interface {
	MigrateDB() error
}
type TenantManagerStorage interface {
	CreateTenant(tenantName string) (*models.Tenant, error)
	CreateSchemaForTenant(tenantID uuid.UUID) error
	AddTenantConnection(tenantID uuid.UUID) (Migrator, error)
	GetAllTenants() ([]models.Tenant, error)
}

type TenantManagerSecretsStorage interface {
	CreateTenantFolder(tenantID uuid.UUID) error
}

type Manager interface {
	InitializeTenant(tenantName string, storage TenantManagerStorage, secretsStorage TenantManagerSecretsStorage) (*models.Tenant, error)
	ConnectToExistingTenants(storage TenantManagerStorage)
}

type manager struct{}

var _ Manager = (*manager)(nil)

func NewManager() Manager {
	return &manager{}
}

// TODO: If any of these operations fail, we should rollback the changes made so far.
func (t *manager) InitializeTenant(tenantName string, storage TenantManagerStorage, secretsStorage TenantManagerSecretsStorage) (*models.Tenant, error) {
	tenant, err := storage.CreateTenant(tenantName)
	if err != nil {
		return nil, err
	}

	tenantId := tenant.ID

	err = secretsStorage.CreateTenantFolder(tenantId)
	if err != nil {
		return nil, err
	}

	err = storage.CreateSchemaForTenant(tenantId)
	if err != nil {
		return nil, err
	}
	tenantStorage, err := storage.AddTenantConnection(tenantId)
	if err != nil {
		return nil, err
	}

	//TODO: Find a better way to handle migrations
	// This is a temporary solution to ensure the tenant database is migrated.
	err = tenantStorage.MigrateDB()
	if err != nil {
		return nil, err
	}
	return tenant, nil
}

func (t *manager) ConnectToExistingTenants(storage TenantManagerStorage) {
	tenants, err := storage.GetAllTenants()
	if err != nil {
		log.Panicf("Error on get all tenants. Code: %v", err)
	}
	log.Printf("Tenants: %v", tenants)
	for _, tenant := range tenants {
		id := tenant.ID
		_, err := storage.AddTenantConnection(id)
		if err != nil {
			log.Printf("WARNING: Error on add tenant connection. Code: %v", err)
			continue
		}
	}
}
