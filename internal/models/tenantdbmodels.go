package models

import (
	"errors"

	"cloud.google.com/go/civil"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

// TODO: Set index? and other gorm tags
// TODO: Set character limit to strings
type Camera struct {
	gorm.Model `json:"-"`
	ID         uint `gorm:"primaryKey" json:"id"`
	CameraConnectionConfig
}

type CameraConnectionConfig struct {
	P2pId string `gorm:"not null;unique,WHERE:deleted_at IS NULL" json:"p2p_id"`
	//TODO: Consider uint16 port
	Port int `gorm:"not null" json:"port"`
	//TODO: Add detect type?
	CameraGroupingId uint            `gorm:"not null" json:"camera_grouping_id"`
	CameraGrouping   *CameraGrouping `gorm:"not null"`
	DdnsIdServerAddr string          `gorm:"not null" json:"ddns_id_server_addr"`
	P2pType          string          `gorm:"not null" json:"p2p_type"`
	OemType          string          `gorm:"not null" json:"oem_type"`
	Protocol         string          `gorm:"not null" json:"protocol"`
}

func (c *Camera) BeforeCreate(tx *gorm.DB) (err error) {
	if c.P2pId == "" {
		return errors.New("p2p_id is required")
	}
	return
}

const (
	ColCameraDailyCrossCountCameraId      = "camera_id"
	ColCameraDailyCrossCountDate          = "date"
	ColCameraDailyCrossCountCrossType     = "cross_type"
	ColCameraDailyCrossCountDetectionType = "detection_type"
)

type CameraDailyCrossCount struct {
	gorm.Model    `json:"-"`
	CameraId      uint          `gorm:"column:camera_id;not null;uniqueIndex:idx_camera_activity,WHERE:deleted_at IS NULL"`
	Camera        *Camera       `gorm:"not null;foreignKey:CameraId"`
	Date          civil.Date    `gorm:"column:date;type:date;not null;uniqueIndex:idx_camera_activity,WHERE:deleted_at IS NULL"`
	CrossType     CrossType     `gorm:"column:cross_type;not null;uniqueIndex:idx_camera_activity,WHERE:deleted_at IS NULL"`
	DetectionType DetectionType `gorm:"column:detection_type;not null;uniqueIndex:idx_camera_activity,WHERE:deleted_at IS NULL"`
	HourlyData    pq.Int32Array `gorm:"type:integer[]"`
}

type CameraGrouping struct {
	gorm.Model `json:"-"`
	ID         uint     `gorm:"primaryKey" json:"id"`
	Name       string   `gorm:"not null" json:"name"`
	Cameras    []Camera `json:"cameras"`
}

func (c *CameraGrouping) BeforeCreate(tx *gorm.DB) (err error) {
	if c.Name == "" {
		return errors.New("name is required")
	}
	return
}
