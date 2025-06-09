package tenantmanager

import (
	"go-listen/internal/models"
	"go-listen/internal/storage"
	"log"
)

// TODO: If any of these operations fail, we should rollback the changes made so far.
func InitializeTenant(tenantName string, storage *storage.Storage) (*models.Tenant, error) {
	tenant, err := storage.CreateTenant(tenantName)
	if err != nil {
		return nil, err
	}

	tenantId := tenant.ID.String()

	err = storage.SecretsStorage.CreateTenantFolder(tenantId)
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

func ConnectToExistingTenants(storage *storage.Storage) {
	tenants, err := storage.GetAllTenants()
	if err != nil {
		log.Panicf("Error on get all tenant ids. Code: %v", err)
	}
	log.Printf("Tenants: %v", tenants)
	for _, tenant := range tenants {
		id := tenant.ID
		_, err := storage.AddTenantConnection(id.String())
		if err != nil {
			log.Println("WARNING: Error on add tenant connection. Code: %v", err)
			continue
		}
	}
}
