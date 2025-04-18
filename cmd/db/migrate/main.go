package main

import (
	"log"

	"go-listen/internal/storage"
)

func main() {
	log.Println("Starting database migration...")

	// Connect to database
	storage, err := storage.NewStorage()
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	// Run migrations
	if err := storage.MigrateDB(); err != nil {
		log.Fatalf("Failed to migrate database: %v", err)
	}

	log.Println("Database migration completed successfully")
}
