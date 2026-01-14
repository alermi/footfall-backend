package models

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	ColInitialInviteSent = "initial_invite_sent"
)

type Tenant struct {
	gorm.Model
	ID                  uuid.UUID `gorm:"type:uuid;default:gen_random_uuid()"`
	Name                string    `gorm:"not null"`
	ClerkOrganizationId *string   `gorm:"uniqueIndex:idx_clerk_org_id,where:clerk_organization_id IS NOT NULL"`
	InitialInviteSent   bool      `gorm:"column:initial_invite_sent;not null;default:false"`
}
