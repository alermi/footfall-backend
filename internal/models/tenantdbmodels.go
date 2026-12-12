package models

import (
	"errors"
	"time"

	"cloud.google.com/go/civil"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

func AllTenantModels() []any {
	return []any{
		&CameraGrouping{},
		&Camera{},
		&CameraDailyCrossCount{},
	}
}

const (
	ColCameraCameraGroupingID = "camera_grouping_id"
	ColCameraP2PID            = "p2p_id"
	ColCameraPort             = "port"
	ColCameraDDNSIDServerAddr = "ddns_id_server_addr"
	ColCameraP2PType          = "p2p_type"
	ColCameraOEMType          = "oem_type"
	ColCameraProtocol         = "protocol"
)

type CameraCredentials struct {
	Username string
	Password string
}

// TODO: Limit the string columns' lengths with a migration in internal/migrator. The schema comes
// from the migrations, not these GORM tags.
type Camera struct {
	gorm.Model       `json:"-"`
	ID               uint             `gorm:"primaryKey" json:"id"`
	CameraGroupingID *uint            `gorm:"column:camera_grouping_id" json:"-"`
	CameraGroupings  []CameraGrouping `gorm:"many2many:camera_camera_grouping;" json:"camera_groupings,omitzero"`
	CameraConnectionConfig
}

type CameraConnectionConfig struct {
	P2PID string `gorm:"column:p2p_id;not null;index:idx_camera_p2p_id_active,unique,where:deleted_at IS NULL" json:"p2p_id"`
	//TODO: Consider uint16 port
	Port int `gorm:"column:port;not null" json:"port"`
	//TODO: Add detect type?
	DDNSIDServerAddr string `gorm:"column:ddns_id_server_addr;not null" json:"ddns_id_server_addr"`
	P2PType          string `gorm:"column:p2p_type;not null" json:"p2p_type"`
	OEMType          string `gorm:"column:oem_type;not null" json:"oem_type"`
	Protocol         string `gorm:"column:protocol;not null" json:"protocol"`
}

func (c *Camera) BeforeCreate(tx *gorm.DB) (err error) {
	if c.P2PID == "" {
		return errors.New("p2p_id is required")
	}
	return
}

const (
	ColCameraCameraGroupingCameraID         = "camera_id"
	ColCameraCameraGroupingCameraGroupingID = "camera_grouping_id"
	ColCameraDailyCrossCountCameraID        = "camera_id"
	ColCameraDailyCrossCountDate            = "date"
	ColCameraDailyCrossCountCrossType       = "cross_type"
	ColCameraDailyCrossCountDetectionType   = "detection_type"
	ColCameraDailyCrossCountHourlyData      = "hourly_data"
	ColCameraDailyCrossCountIsFinalized     = "is_finalized"
)

// No soft delete on this table because it complicates the upsert operation
type CameraDailyCrossCount struct {
	ID        uint `gorm:"primaryKey"`
	CreatedAt time.Time
	UpdatedAt time.Time

	CameraDailyCrossCountKey

	Camera      *Camera       `gorm:"not null;foreignKey:CameraID;constraint:OnDelete:CASCADE"`
	HourlyData  pq.Int32Array `gorm:"column:hourly_data;type:integer[]"`
	IsFinalized bool          `gorm:"column:is_finalized;not null;default:false"`
}

type CameraDailyCrossCountKey struct {
	CameraID      uint          `gorm:"column:camera_id;not null;uniqueIndex:idx_camera_daily_cross_count_unique"`
	Date          civil.Date    `gorm:"column:date;type:date;not null;uniqueIndex:idx_camera_daily_cross_count_unique"`
	CrossType     CrossType     `gorm:"column:cross_type;not null;uniqueIndex:idx_camera_daily_cross_count_unique"`
	DetectionType DetectionType `gorm:"column:detection_type;not null;uniqueIndex:idx_camera_daily_cross_count_unique"`
}
type CameraGrouping struct {
	gorm.Model `json:"-"`
	ID         uint     `gorm:"primaryKey" json:"id"`
	Name       string   `gorm:"not null" json:"name"`
	Cameras    []Camera `gorm:"many2many:camera_camera_grouping;" json:"cameras,omitzero"`
}

type CameraCameraGrouping struct {
	CameraID         uint `gorm:"primaryKey;column:camera_id"`
	CameraGroupingID uint `gorm:"primaryKey;column:camera_grouping_id"`
}

func (c *CameraGrouping) BeforeCreate(tx *gorm.DB) (err error) {
	if c.Name == "" {
		return errors.New("name is required")
	}
	return
}
