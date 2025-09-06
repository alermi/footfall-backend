package main

import (
	"go-listen/internal/constants"
	"go-listen/internal/storage"
	"log"
)

// TODO: Probably don't use auto migrate for this. Use manual migrations.
// TODO: Test running this on production with actual field changes
func main() {
	storage, err := storage.NewStorage(constants.BASE_SCHEMA_NAME)
	if err != nil {
		log.Panicf("Error on storage initialization. Code: %v", err)
	}
	storage.MigrateBaseSchema()
}
