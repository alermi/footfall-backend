package models

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Tenant struct {
	gorm.Model
	ID                  uuid.UUID `gorm:"type:uuid;default:gen_random_uuid()"`
	Name                string    `gorm:"not empty;not null;default:null"`
	ClerkOrganizationId *string   `gorm:"uniqueIndex:idx_clerk_org_id,where:clerk_organization_id IS NOT NULL"`
}
