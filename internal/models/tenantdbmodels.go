package models

import (
	"encoding/json"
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
	gorm.Model      `json:"-"`
	ID              uint             `gorm:"primaryKey" json:"id"`
	Type            CameraType       `gorm:"column:type;not null;check:chk_camera_type,type IN ('raysharp', 'dahua')" json:"type"`
	CameraGroupings []CameraGrouping `gorm:"many2many:camera_camera_grouping;" json:"camera_groupings,omitzero"`
	// Only the details of the camera's own type are set, and the other pointer is nil. MarshalJSON
	// adds their fields to the camera's.
	RaySharp *RaySharpDetails `gorm:"embedded" json:"-"`
	Dahua    *DahuaDetails    `gorm:"embedded" json:"-"`
}

type RaySharpDetails struct {
	P2PID string `gorm:"column:p2p_id;index:idx_camera_p2p_id_active,unique,where:deleted_at IS NULL;check:chk_camera_raysharp,p2p_id <> '' AND num_nonnulls(p2p_id, port, ddns_id_server_addr, p2p_type, oem_type, protocol) = CASE WHEN type = 'raysharp' THEN 6 ELSE 0 END" json:"p2p_id"`
	//TODO: Consider uint16 port
	Port int `gorm:"column:port;check:chk_camera_port,port > 0" json:"port"`
	//TODO: Add detect type?
	DDNSIDServerAddr string `gorm:"column:ddns_id_server_addr" json:"ddns_id_server_addr"`
	P2PType          string `gorm:"column:p2p_type;check:chk_camera_p2p_type,p2p_type <> ''" json:"p2p_type"`
	OEMType          string `gorm:"column:oem_type;check:chk_camera_oem_type,oem_type <> ''" json:"oem_type"`
	Protocol         string `gorm:"column:protocol;check:chk_camera_protocol,protocol <> ''" json:"protocol"`
}

type DahuaDetails struct {
	SerialNumber string `gorm:"column:serial_number;index:idx_camera_serial_number_active,unique,where:deleted_at IS NULL;check:chk_camera_dahua,serial_number <> '' AND (serial_number IS NOT NULL) = (type = 'dahua')" json:"serial_number"`
}

// MarshalJSON puts the details of the camera's type next to its other fields, so that clients get
// one flat object.
func (c Camera) MarshalJSON() ([]byte, error) {
	// alias has the same fields but no methods, so json.Marshal doesn't call this method again.
	type alias Camera
	return json.Marshal(struct {
		alias
		*RaySharpDetails // a nil one is left out
		*DahuaDetails
	}{alias(c), c.RaySharp, c.Dahua})
}

const (
	ColCameraGroupingName                   = "name"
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
	ID        uint      `gorm:"primaryKey" json:"id"`
	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
	Name      string    `gorm:"not null" json:"name"`
	Cameras   []Camera  `gorm:"many2many:camera_camera_grouping;" json:"cameras,omitzero"`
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
