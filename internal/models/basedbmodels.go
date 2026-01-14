package models

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	ColTenantInitialInvitationID = "initial_invitation_id"
)

type Tenant struct {
	gorm.Model
	ID                  uuid.UUID `gorm:"type:uuid;default:gen_random_uuid()"`
	Name                string    `gorm:"not null"`
	ClerkOrganizationId *string   `gorm:"uniqueIndex:idx_clerk_org_id,where:clerk_organization_id IS NOT NULL"`
	InitialInvitationID string    `gorm:"column:initial_invitation_id;not null;default:''"`
}
