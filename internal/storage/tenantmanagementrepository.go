package storage

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/alermi/footfall-backend/internal/models"
)

var ErrTenantNotFound = errors.New("tenant not found")

type TenantManagementRepository struct{}

func (t *TenantManagementRepository) CreateTenant(tx TenantManagementTx, tenantID uuid.UUID, tenantName string) (*models.Tenant, error) {
	if tenantName == "" || tenantID == uuid.Nil {
		return nil, errors.New("tried creating tenant with invalid values")
	}
	tenant := &models.Tenant{ID: tenantID, Name: tenantName}
	if err := tx.Gorm().Create(tenant).Error; err != nil {
		slog.Error("Error creating tenant", "error", err)
		return nil, err
	}
	return tenant, nil
}

func (t *TenantManagementRepository) DeleteTenant(tx TenantManagementTx, tenantID uuid.UUID) error {
	if tenantID == uuid.Nil {
		return errors.New("tried deleting tenant with empty tenantID")
	}
	deleteQuery := tx.Gorm().Delete(&models.Tenant{}, tenantID)
	if err := deleteQuery.Error; err != nil {
		slog.Error("Error deleting tenant", "error", err)
		return err
	}
	rowsAffected := deleteQuery.RowsAffected
	if rowsAffected == 0 {
		return fmt.Errorf("tenant not found: %v", tenantID)
	}
	if rowsAffected > 1 {
		return fmt.Errorf("multiple rows were affected when deleting tenant: %v", tenantID)
	}
	return nil
}

func (t *TenantManagementRepository) Tenants(tx TenantManagementTx) ([]models.Tenant, error) {
	var tenants []models.Tenant
	if err := tx.Gorm().Find(&tenants).Error; err != nil {
		slog.Error("Error getting all tenants", "error", err)
		return nil, err
	}
	return tenants, nil
}

func (t *TenantManagementRepository) SetClerkOrgID(tx TenantManagementTx, tenantID uuid.UUID, clerkOrgID string) error {
	if tenantID == uuid.Nil {
		return errors.New("tried setting Clerk Org ID with empty tenantID")
	}
	if clerkOrgID == "" {
		return errors.New("tried setting Clerk Org ID with empty Clerk Org ID")
	}

	updateQuery := tx.Gorm().Model(&models.Tenant{}).Where("id = ?", tenantID).Update("clerk_organization_id", clerkOrgID)
	if err := updateQuery.Error; err != nil {
		slog.Error("Error setting Clerk Org ID", "error", err)
		return err
	}
	rowsAffected := updateQuery.RowsAffected
	if rowsAffected == 0 {
		return fmt.Errorf("no rows affected when setting Clerk Org ID for tenant %v", tenantID)
	}
	if rowsAffected > 1 {
		return fmt.Errorf("multiple rows were affected when setting Clerk Org ID for tenant %v", tenantID)
	}
	return nil
}

func (t *TenantManagementRepository) ClearClerkOrgID(tx TenantManagementTx, tenantID uuid.UUID) error {
	if tenantID == uuid.Nil {
		return errors.New("tried clearing Clerk Org ID with empty tenantID")
	}

	updateQuery := tx.Gorm().Model(&models.Tenant{}).Where("id = ?", tenantID).Update("clerk_organization_id", nil)
	if err := updateQuery.Error; err != nil {
		slog.Error("Error clearing Clerk Org ID", "error", err)
		return err
	}
	rowsAffected := updateQuery.RowsAffected
	if rowsAffected == 0 {
		return fmt.Errorf("no rows affected when clearing Clerk Org ID for tenant %v", tenantID)
	}
	if rowsAffected > 1 {
		return fmt.Errorf("multiple rows were affected when clearing Clerk Org ID for tenant %v", tenantID)
	}
	return nil
}

func (t *TenantManagementRepository) ClerkOrgIDByTenantID(tx TenantManagementTx, tenantID uuid.UUID) (string, error) {
	if tenantID == uuid.Nil {
		return "", errors.New("tried getting Clerk Org ID with empty tenantID")
	}
	var tenant models.Tenant
	if err := tx.Gorm().Where("id = ?", tenantID).First(&tenant).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", fmt.Errorf("%w: id %s", ErrTenantNotFound, tenantID)
		}
		slog.Error("Error getting Clerk Org ID by Tenant ID", "error", err)
		return "", err
	}
	if tenant.ClerkOrganizationID == nil {
		return "", nil
	}
	return *tenant.ClerkOrganizationID, nil
}
func (t *TenantManagementRepository) ClerkOrgIDByTenantIDForUpdate(tx TenantManagementTx, tenantID uuid.UUID) (string, error) {
	if tenantID == uuid.Nil {
		return "", errors.New("tried getting Clerk Org ID with empty tenantID")
	}
	var tenant models.Tenant
	if err := tx.Gorm().Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", tenantID).First(&tenant).Error; err != nil {
		slog.Error("Error getting Clerk Org ID by Tenant ID for update", "error", err)
		return "", err
	}
	if tenant.ClerkOrganizationID == nil {
		return "", nil
	}
	return *tenant.ClerkOrganizationID, nil
}

func (t *TenantManagementRepository) TenantByClerkOrgID(tx TenantManagementTx, clerkOrgID string) (*models.Tenant, error) {
	if clerkOrgID == "" {
		return nil, errors.New("tried getting tenant with empty Clerk Org ID")
	}
	var tenant models.Tenant
	if err := tx.Gorm().Where("clerk_organization_id = ?", clerkOrgID).First(&tenant).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("%w: clerk org %s", ErrTenantNotFound, clerkOrgID)
		}
		slog.Error("Error getting tenant by Clerk Org ID", "error", err)
		return nil, err
	}
	return &tenant, nil
}

func (t *TenantManagementRepository) SetInitialInviteID(tx TenantManagementTx, tenantID uuid.UUID, invitationID string) error {
	if tenantID == uuid.Nil {
		return errors.New("tried setting Sent Initial Invite with empty tenantID")
	}
	if invitationID == "" {
		return errors.New("tried setting Sent Initial Invite with empty invitation ID")
	}
	updateQuery := tx.Gorm().Model(&models.Tenant{}).Where("id = ?", tenantID).Update(models.ColTenantInitialInvitationID, invitationID)
	if err := updateQuery.Error; err != nil {
		slog.Error("Error setting Sent Initial Invite", "error", err)
		return err
	}
	rowsAffected := updateQuery.RowsAffected
	if rowsAffected == 0 {
		return fmt.Errorf("no rows affected when setting initial invite ID for tenant %v", tenantID)
	}
	if rowsAffected > 1 {
		return fmt.Errorf("multiple rows were affected when setting initial invite ID for tenant %v", tenantID)
	}
	return nil
}

func (t *TenantManagementRepository) ClearInitialInviteID(tx TenantManagementTx, tenantID uuid.UUID) error {
	if tenantID == uuid.Nil {
		return errors.New("tried clearing Sent Initial Invite with empty tenantID")
	}
	updateQuery := tx.Gorm().Model(&models.Tenant{}).Where("id = ?", tenantID).Update(models.ColTenantInitialInvitationID, nil)
	if err := updateQuery.Error; err != nil {
		slog.Error("Error clearing Sent Initial Invite", "error", err)
		return err
	}
	rowsAffected := updateQuery.RowsAffected
	if rowsAffected == 0 {
		return fmt.Errorf("no rows affected when clearing initial invite ID for tenant %v", tenantID)
	}
	if rowsAffected > 1 {
		return fmt.Errorf("multiple rows were affected when clearing initial invite ID for tenant %v", tenantID)
	}
	return nil
}

func (t *TenantManagementRepository) InitialInviteIDForUpdate(tx TenantManagementTx, tenantID uuid.UUID) (string, error) {
	if tenantID == uuid.Nil {
		return "", errors.New("tried getting Sent Initial Invite with empty tenantID")
	}
	var tenant models.Tenant

	if err := tx.Gorm().Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", tenantID).First(&tenant).Error; err != nil {
		slog.Error("Error getting Sent Initial Invite", "error", err)
		return "", err
	}
	if tenant.InitialInvitationID == nil {
		return "", nil
	}
	return *tenant.InitialInvitationID, nil
}

func (t *TenantManagementRepository) CheckIfTenantExists(tx TenantManagementTx, tenantID uuid.UUID) (bool, error) {
	if tenantID == uuid.Nil {
		return false, errors.New("tried checking if tenant exists with empty tenantID")
	}
	var tenant models.Tenant
	if err := tx.Gorm().Where("id = ?", tenantID).First(&tenant).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (t *TenantManagementRepository) TenantByID(tx TenantManagementTx, tenantID uuid.UUID) (*models.Tenant, error) {
	if tenantID == uuid.Nil {
		return nil, errors.New("tried getting tenant with empty tenantID")
	}
	var tenant models.Tenant
	if err := tx.Gorm().Where("id = ?", tenantID).First(&tenant).Error; err != nil {
		return nil, err
	}
	return &tenant, nil
}
