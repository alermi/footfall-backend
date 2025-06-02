package tenantmodels

import (
	"cloud.google.com/go/civil"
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
	CameraGroupingId uint            `gorm:"not null"`
	CameraGrouping   *CameraGrouping `gorm:"not null"`
	DdnsIdServerAddr string          `gorm:"not null"`
	P2pType          string          `gorm:"not null"`
	OemType          string          `gorm:"not null"`
	Protocol         string          `gorm:"not null"`
}

type CameraDailyCrossCount struct {
	gorm.Model
	CameraId      uint          `gorm:"not null;uniqueIndex:idx_camera_activity,WHERE:deleted_at IS NULL"`
	Camera        *Camera       `gorm:"not null;foreignKey:CameraId"`
	Date          civil.Date    `gorm:"type:date;not null;uniqueIndex:idx_camera_activity,WHERE:deleted_at IS NULL"`
	CrossType     string        `gorm:"not null;uniqueIndex:idx_camera_activity,WHERE:deleted_at IS NULL"`
	DetectionType string        `gorm:"not null;uniqueIndex:idx_camera_activity,WHERE:deleted_at IS NULL"`
	HourlyData    pq.Int32Array `gorm:"type:integer[]"`
}

type CameraGrouping struct {
	gorm.Model
	Name    string `gorm:"not null"`
	Cameras []Camera
}
