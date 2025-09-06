package main

import (
	"go-listen/internal/constants"
	"go-listen/internal/storage"
	"go-listen/internal/tenantmanager"
	"log"
)

// TODO: Test running this on production with actual field changes and tenants
// TODO: Probably don't use auto migrate for this. Use manual migrations.
func main() {
	storage, err := storage.NewStorage(constants.BASE_SCHEMA_NAME)
	if err != nil {
		log.Panicf("Error on storage initialization. Code: %v", err)
	}

	tenantmanager.ConnectToExistingTenants(storage)

	tenantConnections := storage.GetAllTenantConnections()
	for _, tenantConnection := range tenantConnections {
		err := tenantConnection.MigrateDB()
		if err != nil {
			log.Panicf("Error on migrate DB. Code: %v", err)
		}
	}

}
