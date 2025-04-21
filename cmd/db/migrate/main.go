package main

import "go-listen/internal/storage"

func main() {
	storage, err := storage.NewStorage()
	if err != nil {
		panic(err)
	}
	storage.MigrateDB()
}
