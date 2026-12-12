package models

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func AllTenantManagementModels() []any {
	return []any{
		&Tenant{},
	}
}

const (
	ColTenantInitialInvitationID = "initial_invitation_id"
)

type Tenant struct {
	gorm.Model          `json:"-"`
	ID                  uuid.UUID `gorm:"type:uuid;default:gen_random_uuid()" json:"id"`
	Name                string    `gorm:"not null" json:"name"`
	ClerkOrganizationID *string   `gorm:"default:null;uniqueIndex:idx_clerk_org_id,where:clerk_organization_id IS NOT NULL" json:"clerk_organization_id"`
	InitialInvitationID string    `gorm:"column:initial_invitation_id;not null;default:''" json:"initial_invitation_id"`
}
