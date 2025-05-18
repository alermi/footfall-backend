package main

import (
	"go-listen/internal/devutils"
	"go-listen/internal/storage"
)

// TODO: Make sure this never runs on production
// This is only for testing purposes
func main() {
	storage, err := storage.NewStorage()
	if err != nil {
		panic(err)
	}
	devutils.Seed(storage, storage.SecretsStorage)
}
