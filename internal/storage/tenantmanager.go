package storage

import (
	"go-listen/internal/models"
	"log"

	"github.com/google/uuid"
)

type TenantManager interface {
	InitializeTenant(tenantName string) (*models.Tenant, error)
	ConnectToExistingTenants()
	SetClerkOrgID(tenantID uuid.UUID, clerkOrgID string) error
	GetTenantByClerkOrgID(clerkOrgID string) (*models.Tenant, error)
	GetClerkOrgIdByTenantID(tenantID uuid.UUID) (string, error)
}

type manager struct {
	storage        *Storage
	secretsStorage *SecretsStorage
}

var _ TenantManager = (*manager)(nil)

func NewManager(storage *Storage, secretsStorage *SecretsStorage) TenantManager {
	return &manager{
		storage:        storage,
		secretsStorage: secretsStorage,
	}
}

// TODO: If any of these operations fail, we should rollback the changes made so far.
func (t *manager) InitializeTenant(tenantName string) (*models.Tenant, error) {
	tenant, err := t.storage.CreateTenant(tenantName)
	if err != nil {
		return nil, err
	}

	tenantId := tenant.ID

	err = t.secretsStorage.CreateTenantFolder(tenantId)
	if err != nil {
		return nil, err
	}

	err = t.storage.CreateSchemaForTenant(tenantId)
	if err != nil {
		return nil, err
	}
	tenantStorage, err := t.storage.AddTenantConnection(tenantId)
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

func (t *manager) ConnectToExistingTenants() {
	tenants, err := t.storage.GetAllTenants()
	if err != nil {
		log.Panicf("Error on get all tenants. Code: %v", err)
	}
	log.Printf("Tenants: %v", tenants)
	for _, tenant := range tenants {
		id := tenant.ID
		_, err := t.storage.AddTenantConnection(id)
		if err != nil {
			log.Printf("WARNING: Error on add tenant connection. Code: %v", err)
			continue
		}
	}
}

func (t *manager) SetClerkOrgID(tenantID uuid.UUID, clerkOrgID string) error {
	return t.storage.SetClerkOrgID(tenantID, clerkOrgID)
}

func (t *manager) GetTenantByClerkOrgID(clerkOrgID string) (*models.Tenant, error) {
	return t.storage.GetTenantByClerkOrgID(clerkOrgID)
}

func (t *manager) GetClerkOrgIdByTenantID(tenantID uuid.UUID) (string, error) {
	return t.storage.GetClerkOrgIdByTenantID(tenantID)
}
