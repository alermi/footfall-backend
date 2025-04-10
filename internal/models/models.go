package models

import (
	"time"

	"gorm.io/gorm"
)

// TODO: Set index? and other gorm tags
type Camera struct {
	gorm.Model
	P2pId string `gorm:"not null;unique"`
}

type CameraActivity struct {
	gorm.Model
	CameraId     uint      `gorm:"not null;uniqueIndex:idx_camera_activity"`
	Camera       *Camera   `gorm:"not null;foreignKey:CameraId"`
	Timestamp    time.Time `gorm:"not null;uniqueIndex:idx_camera_activity"`
	ActivityType string    `gorm:"not null;uniqueIndex:idx_camera_activity"`
	Count        uint64    `gorm:"not null"`
}
