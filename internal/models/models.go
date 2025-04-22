package models

import (
	"time"

	"github.com/lib/pq"
	"gorm.io/gorm"
)

// TODO: Set index? and other gorm tags
type Camera struct {
	gorm.Model
	P2pId string `gorm:"not null;unique,WHERE:deleted_at IS NULL"`
	//TODO: Consider uint16 port
	Port int `gorm:"not null"`
	//TODO: Add detect type?
}

type CameraCrossCount struct {
	gorm.Model
	CameraId      uint      `gorm:"not null;uniqueIndex:idx_camera_activity,WHERE:deleted_at IS NULL"`
	Camera        *Camera   `gorm:"not null;foreignKey:CameraId"`
	Timestamp     time.Time `gorm:"not null;uniqueIndex:idx_camera_activity,WHERE:deleted_at IS NULL"`
	CrossType     string    `gorm:"not null;uniqueIndex:idx_camera_activity,WHERE:deleted_at IS NULL"`
	DetectionType string    `gorm:"not null;uniqueIndex:idx_camera_activity,WHERE:deleted_at IS NULL"`
	Count         uint64    `gorm:"not null"`
}

type CameraDailyCrossCount struct {
	gorm.Model
	CameraId      uint          `gorm:"not null;uniqueIndex:idx_camera_activity,WHERE:deleted_at IS NULL"`
	Camera        *Camera       `gorm:"not null;foreignKey:CameraId"`
	Day           time.Time     `gorm:"type:date;not null;uniqueIndex:idx_camera_activity,WHERE:deleted_at IS NULL"`
	CrossType     string        `gorm:"not null;uniqueIndex:idx_camera_activity,WHERE:deleted_at IS NULL"`
	DetectionType string        `gorm:"not null;uniqueIndex:idx_camera_activity,WHERE:deleted_at IS NULL"`
	HourlyData    pq.Int32Array `gorm:"type:integer[]"`
}

type Date struct {
	Year  int
	Month int
	Day   int
}
