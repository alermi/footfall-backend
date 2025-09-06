package main

import (
	"errors"
	"go-listen/internal/constants"
	"go-listen/internal/storage"
)

func main() {
	storage, err := storage.NewStorage(constants.BASE_SCHEMA_NAME)
	if err != nil {
		panic(err)
	}

	exists, err := storage.CheckSchemaExists(constants.BASE_SCHEMA_NAME)
	if err != nil {
		panic(err)
	}

	if exists {
		panic(errors.New("base schema already exists"))
	}

	err = storage.CreateBaseSchema()
	if err != nil {
		panic(err)
	}
}
