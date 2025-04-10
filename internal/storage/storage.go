package storage

import (
	"log"
	"os"

	"go-listen/internal/models"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func ConnectDB() (*gorm.DB, error) {
	dsn, _ := os.LookupEnv("GORM_DSN")
	//TODO: Delete
	log.Println("Connecting to database with DSN:", dsn)
	return gorm.Open(postgres.Open(dsn), &gorm.Config{})
}

// TODO: Get rid of auto migrate
func MigrateDB(db *gorm.DB) error {
	return db.AutoMigrate(
		&models.Camera{},
		&models.CameraActivity{},
	)
}
