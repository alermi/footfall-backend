package main

import (
	"go-listen/internal/constants"
	"go-listen/internal/devutils"
	"go-listen/internal/storage"
)

// TODO: Make sure this never runs on production
// This is only for testing purposes
func main() {
	storage, err := storage.NewStorage(constants.BASE_SCHEMA_NAME)
	if err != nil {
		panic(err)
	}
	devutils.SeedTenants(storage, storage.SecretsStorage)
}
