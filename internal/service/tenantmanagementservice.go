package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go-listen/internal/compensator"
	"go-listen/internal/constants"
	"go-listen/internal/models"
	"go-listen/internal/storage"
	"log/slog"
	"strings"
	"time"

	"github.com/clerk/clerk-sdk-go/v2/invitation"
	"github.com/clerk/clerk-sdk-go/v2/organization"
	"github.com/google/uuid"
)

const (
	canCreateOrgForTenant = "canCreateOrgForTenant"
)

type TenantManagementService struct {
	tenantManagementRepository *storage.TenantManagementRepository
	tenantManagementStore      *storage.TenantManagementStore
	secretsStorage             *storage.SecretsStorage
	schemaManager              *storage.SchemaManager
	tenantRepository           *storage.TenantRepository
	tenantStore                *storage.TenantStore
	baseStore                  *storage.BaseStore
}

func NewTenantManagementService(
	tenantManagementRepository *storage.TenantManagementRepository,
	tenantManagementStore *storage.TenantManagementStore,
	secretsStorage *storage.SecretsStorage,
	schemaManager *storage.SchemaManager,
	tenantRepository *storage.TenantRepository,
	tenantStore *storage.TenantStore,
	baseStore *storage.BaseStore,
) *TenantManagementService {
	return &TenantManagementService{
		tenantManagementRepository: tenantManagementRepository,
		tenantManagementStore:      tenantManagementStore,
		secretsStorage:             secretsStorage,
		schemaManager:              schemaManager,
		tenantRepository:           tenantRepository,
		tenantStore:                tenantStore,
		baseStore:                  baseStore,
	}
}

// TODO: Improve rollback by determining the uuid initially, and creating the secrets folder first, then the tenant.
func (t *TenantManagementService) InitializeTenant(ctx context.Context, tenantName string) (tenant *models.Tenant, retErr error) {
	comp := compensator.NewCompensator(2)
	defer func() {
		if err := comp.ExecuteRollbacks(ctx); err != nil {
			slog.Error("Error executing rollbacks", "error", err)
		}
	}()

	tenant, err := t.createTenant(ctx, tenantName)
	if err != nil {
		return nil, fmt.Errorf("failed to create tenant: %w", err)
	}
	comp.AddRollback(func(rollbackCtx context.Context) error {
		return t.rollbackTenantCreation(rollbackCtx, tenant)
	})

	err = t.secretsStorage.CreateTenantFolder(tenant.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to create tenant secrets folder: %w", err)
	}
	comp.AddRollback(func(rollbackCtx context.Context) error {
		//TODO: Make this take in a context
		return t.secretsStorage.DeleteTenantFolder(tenant.ID)
	})

	comp.SetSuccess()
	return tenant, nil
}

func (t *TenantManagementService) createTenant(ctx context.Context, tenantName string) (*models.Tenant, error) {
	var tenant *models.Tenant
	err := t.baseStore.WithTx(ctx, func(tx storage.BaseTx) error {
		err := t.tenantManagementStore.WithTenantManagementTxOnBaseTx(ctx, tx, func(tx storage.TenantManagementTx) error {
			var err error
			tenant, err = t.tenantManagementRepository.CreateTenant(tx, tenantName)
			if err != nil {
				return err
			}
			return nil
		})
		if err != nil {
			return err
		}
		tenantSchemaName, err := storage.GetSchemaNameFromTenantID(tenant.ID)
		if err != nil {
			return err
		}
		if err := t.schemaManager.CreateSchemaWithExecutor(tx.Gorm(), tenantSchemaName); err != nil {
			return err
		}
		return t.tenantStore.WithTenantTxOnBaseTx(ctx, tx, tenant.ID, func(tenantTx storage.TenantTx) error {
			//TODO: Find a better way to handle migrations
			// This is a temporary solution to ensure the tenant database is initialized.
			return t.tenantRepository.MigrateTenantSchema(tenantTx)
		})
	})
	if err != nil {
		return nil, err
	}
	return tenant, nil
}

func (t *TenantManagementService) rollbackTenantCreation(ctx context.Context, tenant *models.Tenant) error {
	slog.Info("Rolling back tenant creation", "id", tenant.ID)
	cleanupCtx := context.WithoutCancel(ctx)
	return t.baseStore.WithTx(cleanupCtx, func(tx storage.BaseTx) error {
		var joinedErr error

		err := t.tenantManagementStore.WithTenantManagementTxOnBaseTx(cleanupCtx, tx, func(tx storage.TenantManagementTx) error {
			return t.tenantManagementRepository.DeleteTenant(tx, tenant.ID)
		})
		if err != nil {
			joinedErr = errors.Join(joinedErr, err)
		}

		tenantSchemaName, err := storage.GetSchemaNameFromTenantID(tenant.ID)
		if err != nil {
			return errors.Join(joinedErr, err)
		}
		if err := t.schemaManager.DeleteSchemaWithExecutor(tx.Gorm(), tenantSchemaName); err != nil {
			joinedErr = errors.Join(joinedErr, err)
		}
		return joinedErr
	})
}

// TODO: Delete, switch to another tool
func (t *TenantManagementService) MigrateTenantSchema(ctx context.Context, tenantID uuid.UUID) error {
	return t.tenantStore.WithTenantTx(ctx, tenantID, func(tx storage.TenantTx) error {
		return t.tenantRepository.MigrateTenantSchema(tx)
	})
}

// TODO: Probably move out of here, into a separate flow
func (t *TenantManagementService) InitializeTenantManagementSchema(ctx context.Context) error {
	return t.baseStore.WithTx(ctx, func(tx storage.BaseTx) error {
		err := t.schemaManager.CreateSchemaWithExecutor(tx.Gorm(), t.tenantManagementStore.GetTenantManagementSchemaName())
		if err != nil {
			return err
		}
		return t.tenantManagementStore.WithTenantManagementTxOnBaseTx(ctx, tx, func(tx storage.TenantManagementTx) error {
			return t.tenantManagementRepository.MigrateTenantManagementSchema(tx)
		})

	})
}

// TODO: Delete, switch to another tool
func (t *TenantManagementService) MigrateTenantManagementSchema(ctx context.Context) error {
	return t.tenantManagementStore.WithTenantManagementTx(ctx, func(tx storage.TenantManagementTx) error {
		return t.tenantManagementRepository.MigrateTenantManagementSchema(tx)
	})
}

func (t *TenantManagementService) GetAllTenantSchemas() ([]string, error) {
	schemas, err := t.schemaManager.GetAllSchemas()
	if err != nil {
		slog.Error("Error getting all schemas", "error", err)
		return nil, err
	}
	tenantSchemas := make([]string, 0)
	for _, schema := range schemas {
		if strings.HasPrefix(schema, constants.TENANT_SCHEMA_PREFIX) {
			tenantSchemas = append(tenantSchemas, schema)
		}
	}
	return tenantSchemas, nil
}

func (t *TenantManagementService) GetAllTenants(ctx context.Context) ([]models.Tenant, error) {
	var tenants []models.Tenant
	if err := t.tenantManagementStore.WithTenantManagementTx(ctx, func(tx storage.TenantManagementTx) error {
		var err error
		tenants, err = t.tenantManagementRepository.GetAllTenants(tx)
		return err
	}); err != nil {
		slog.Error("Error fetching all tenants", "error", err)
		return nil, err
	}
	return tenants, nil
}

func (t *TenantManagementService) GetTenantByClerkOrgID(ctx context.Context, clerkOrgID string) (*models.Tenant, error) {
	var tenant *models.Tenant
	if err := t.tenantManagementStore.WithTenantManagementTx(ctx, func(tx storage.TenantManagementTx) error {
		var err error
		tenant, err = t.tenantManagementRepository.GetTenantByClerkOrgID(tx, clerkOrgID)
		return err
	}); err != nil {
		slog.Error("Error fetching tenant by clerk id", "error", err)
		return nil, err
	}
	return tenant, nil
}

func (t *TenantManagementService) GetClerkOrgIdByTenantID(ctx context.Context, tenantID uuid.UUID) (string, error) {
	var clerkOrgID string
	if err := t.tenantManagementStore.WithTenantManagementTx(ctx, func(tx storage.TenantManagementTx) error {
		var err error
		clerkOrgID, err = t.tenantManagementRepository.GetClerkOrgIdByTenantID(tx, tenantID)
		return err
	}); err != nil {
		slog.Error("Error fetching clerk id by tenant id", "error", err)
		return "", err
	}
	return clerkOrgID, nil
}

// AssociateTenantWithClerkOrg associates a tenant with a Clerk organization by:
// 1. Updating the database to store the Clerk organization ID
// 2. Updating the Clerk organization's public metadata with the tenant ID
// This ensures bidirectional sync between your system and Clerk.
func (t *TenantManagementService) AssociateTenantWithClerkOrg(ctx context.Context, tenantID uuid.UUID, clerkOrgID string) error {
	comp := compensator.NewCompensator(1)
	defer func() {
		if err := comp.ExecuteRollbacks(ctx); err != nil {
			slog.Error("Error executing rollbacks", "error", err)
		}
	}()

	err := t.tenantManagementStore.WithTenantManagementTx(ctx, func(tx storage.TenantManagementTx) error {
		currTenantClerkOrgID, err := t.tenantManagementRepository.GetClerkOrgIdByTenantIDForUpdate(tx, tenantID)
		if err != nil {
			return fmt.Errorf("failed to get Clerk org ID from database: %w", err)
		}
		if currTenantClerkOrgID != "" {
			return fmt.Errorf("tenant %s is already associated with Clerk org %s", tenantID, currTenantClerkOrgID)
		}
		return t.tenantManagementRepository.SetClerkOrgID(tx, tenantID, clerkOrgID)
	})

	if err != nil {
		return fmt.Errorf("failed to set Clerk org ID in database: %w", err)
	}
	comp.AddRollback(func(ctx context.Context) error {
		return t.tenantManagementStore.WithTenantManagementTx(ctx, func(tx storage.TenantManagementTx) error {
			return t.tenantManagementRepository.SetClerkOrgID(tx, tenantID, "")
		})
	})
	if err := t.updateClerkOrganizationMetadata(ctx, clerkOrgID, tenantID); err != nil {
		return fmt.Errorf("failed to update Clerk organization metadata: %w", err)
	}
	comp.AddRollback(func(ctx context.Context) error {
		return t.updateClerkOrganizationMetadata(ctx, clerkOrgID, uuid.Nil)
	})

	comp.SetSuccess()
	return nil
}

// This should only successfully run once per tenant unless the initial invite is later cancelled
func (t *TenantManagementService) SendInitialTenantInvite(ctx context.Context, tenantID uuid.UUID, emailAddress string) error {
	if tenantID == uuid.Nil {
		return fmt.Errorf("tenant ID is nil")
	}
	if emailAddress == "" {
		return fmt.Errorf("email address is empty")
	}
	comp := compensator.NewCompensator(1)
	defer func() {
		if err := comp.ExecuteRollbacks(ctx); err != nil {
			slog.Error("Error executing rollbacks", "error", err)
		}
	}()

	err := t.tenantManagementStore.WithTenantManagementTx(ctx, func(tx storage.TenantManagementTx) error {
		initialInviteID, err := t.tenantManagementRepository.GetInitialInviteIDForUpdate(tx, tenantID)
		if err != nil {
			return fmt.Errorf("failed to get status of initial invite: %w", err)
		}
		if initialInviteID != "" {
			return errors.New("the initial invite was already sent previously")
		}
		metadata := map[string]string{canCreateOrgForTenant: tenantID.String()}
		metadataBytes, err := json.Marshal(metadata)
		if err != nil {
			return fmt.Errorf("error marshaling metadata: %w", err)
		}
		rawMessage := json.RawMessage(metadataBytes)

		clerkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		//TODO: Move this clerk API call to outside of the transaction
		inv, err := invitation.Create(clerkCtx, &invitation.CreateParams{
			EmailAddress:   emailAddress,
			PublicMetadata: &rawMessage,
		})
		if err != nil {
			slog.Error("Error creating user invitation", "error", err)
			return fmt.Errorf("error creating user invitation: %w", err)
		}
		comp.AddRollback(func(ctx context.Context) error {
			_, err := invitation.Revoke(ctx, inv.ID)
			return err
		})
		if err = t.tenantManagementRepository.SetInitialInviteID(tx, tenantID, inv.ID); err != nil {
			return fmt.Errorf("failed to set initial invite ID: %w", err)
		}
		slog.Info("Initial tenant invite sent", "tenantID", tenantID, "inviteID", inv.ID)
		return nil
	})
	if err != nil {
		return fmt.Errorf("failed to send initial invite: %w", err)
	}
	comp.SetSuccess()
	return nil
}

func (t *TenantManagementService) RevokeInitialTenantInvite(ctx context.Context, tenantID uuid.UUID) error {
	if tenantID == uuid.Nil {
		return fmt.Errorf("tenant ID is nil")
	}
	comp := compensator.NewCompensator(1)
	defer func() {
		if err := comp.ExecuteRollbacks(ctx); err != nil {
			slog.Error("Error executing rollbacks", "error", err)
		}
	}()

	err := t.tenantManagementStore.WithTenantManagementTx(ctx, func(tx storage.TenantManagementTx) error {
		initialInviteID, err := t.tenantManagementRepository.GetInitialInviteIDForUpdate(tx, tenantID)
		if err != nil {
			return fmt.Errorf("failed to get status of initial invite: %w", err)
		}
		if initialInviteID == "" {
			return errors.New("the initial invite does not exist")
		}
		if err = t.tenantManagementRepository.SetInitialInviteID(tx, tenantID, ""); err != nil {
			return fmt.Errorf("failed to set initial invite ID: %w", err)
		}

		clerkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		inv, err := invitation.Revoke(clerkCtx, initialInviteID)
		if err != nil {
			slog.Error("Error revoking user invitation", "error", err)
			return fmt.Errorf("error revoking user invitation: %w", err)
		}

		slog.Info("Initial tenant invite revoked", "tenantID", tenantID, "inviteID", inv.ID)
		return nil
	})
	if err != nil {
		return fmt.Errorf("failed to revoke initial invite: %w", err)
	}
	comp.SetSuccess()
	return nil
}

// updateClerkOrganizationMetadata updates the Clerk organization's public metadata
// to include the tenant ID. This allows Clerk to reference back to your tenant.
func (t *TenantManagementService) updateClerkOrganizationMetadata(ctx context.Context, clerkOrgID string, tenantID uuid.UUID) error {
	// Create metadata payload
	metadata := map[string]interface{}{
		"tenantId": tenantID.String(),
	}

	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("failed to marshal metadata: %w", err)
	}

	// Update Clerk organization metadata
	params := &organization.UpdateMetadataParams{
		PublicMetadata: (*json.RawMessage)(&metadataJSON),
	}
	clerkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err = organization.UpdateMetadata(clerkCtx, clerkOrgID, params)
	if err != nil {
		slog.Error("Failed to update Clerk organization metadata", "clerkOrgID", clerkOrgID, "tenantID", tenantID, "error", err)
		return err
	}

	slog.Info("Successfully updated Clerk organization metadata", "clerkOrgID", clerkOrgID, "tenantID", tenantID)
	return nil
}
