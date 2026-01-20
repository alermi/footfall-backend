package service

import (
	"context"
	"errors"
	"fmt"
	"go-listen/internal/auth"
	"go-listen/internal/compensator"
	"go-listen/internal/constants"
	"go-listen/internal/models"
	"go-listen/internal/storage"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
)

type TenantManagementService struct {
	tenantManagementRepository *storage.TenantManagementRepository
	tenantManagementStore      *storage.TenantManagementStore
	secretsStorage             *storage.SecretsStorage
	schemaManager              *storage.SchemaManager
	tenantRepository           *storage.TenantRepository
	tenantStore                *storage.TenantStore
	baseStore                  *storage.BaseStore
	authService                auth.AuthService
}

func NewTenantManagementService(
	tenantManagementRepository *storage.TenantManagementRepository,
	tenantManagementStore *storage.TenantManagementStore,
	secretsStorage *storage.SecretsStorage,
	schemaManager *storage.SchemaManager,
	tenantRepository *storage.TenantRepository,
	tenantStore *storage.TenantStore,
	baseStore *storage.BaseStore,
	authService auth.AuthService,
) *TenantManagementService {
	return &TenantManagementService{
		tenantManagementRepository: tenantManagementRepository,
		tenantManagementStore:      tenantManagementStore,
		secretsStorage:             secretsStorage,
		schemaManager:              schemaManager,
		tenantRepository:           tenantRepository,
		tenantStore:                tenantStore,
		baseStore:                  baseStore,
		authService:                authService,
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

func (t *TenantManagementService) CheckIfTenantExists(ctx context.Context, tenantID uuid.UUID) (bool, error) {
	var tenantExists bool
	if err := t.tenantManagementStore.WithTenantManagementTx(ctx, func(tx storage.TenantManagementTx) error {
		var err error
		tenantExists, err = t.tenantManagementRepository.CheckIfTenantExists(tx, tenantID)
		return err
	}); err != nil {
		slog.Error("Error checking if tenant exists", "error", err)
		return false, err
	}
	return tenantExists, nil
}

func (t *TenantManagementService) associateTenantWithClerkOrgInternal(ctx context.Context, tenantID uuid.UUID, clerkOrgID string, comp *compensator.Compensator) error {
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
			return t.tenantManagementRepository.ClearClerkOrgID(tx, tenantID)
		})
	})
	if err := t.authService.AttachTenantIDToClerkOrg(ctx, clerkOrgID, tenantID); err != nil {
		return fmt.Errorf("failed to update Clerk organization metadata: %w", err)
	}
	comp.AddRollback(func(ctx context.Context) error {
		return t.authService.ClearTenantIDFromClerkOrg(ctx, clerkOrgID)
	})

	return nil
}

func (t *TenantManagementService) AssociateTenantWithClerkOrg(ctx context.Context, tenantID uuid.UUID, clerkOrgID string) error {
	comp := compensator.NewCompensator(2)
	defer func() {
		if err := comp.ExecuteRollbacks(ctx); err != nil {
			slog.Error("Error executing rollbacks", "error", err)
		}
	}()

	if err := t.associateTenantWithClerkOrgInternal(ctx, tenantID, clerkOrgID, comp); err != nil {
		return err
	}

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
		clerkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		//TODO: Move this clerk API call to outside of the transaction
		inviteID, err := t.authService.SendOrgCreationInvite(clerkCtx, emailAddress, tenantID)
		if err != nil {
			return fmt.Errorf("failed to send org creation invite: %w", err)
		}
		comp.AddRollback(func(ctx context.Context) error {
			err := t.authService.RevokeInvite(ctx, inviteID)
			return err
		})
		if err = t.tenantManagementRepository.SetInitialInviteID(tx, tenantID, inviteID); err != nil {
			return fmt.Errorf("failed to set initial invite ID: %w", err)
		}
		slog.Info("Initial tenant invite sent", "tenantID", tenantID, "inviteID", inviteID)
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
		comp.AddRollback(func(ctx context.Context) error {
			return t.tenantManagementStore.WithTenantManagementTx(ctx, func(newTx storage.TenantManagementTx) error {
				return t.tenantManagementRepository.SetInitialInviteID(newTx, tenantID, initialInviteID)
			})
		})

		clerkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		//TODO: Move this clerk API call to outside of the transaction
		err = t.authService.RevokeInvite(clerkCtx, initialInviteID)
		if err != nil {
			return fmt.Errorf("failed to revoke initial invite: %w", err)
		}

		slog.Info("Initial tenant invite revoked", "tenantID", tenantID, "inviteID", initialInviteID)
		return nil
	})
	if err != nil {
		return fmt.Errorf("failed to revoke initial invite: %w", err)
	}
	comp.SetSuccess()
	return nil
}

// TODO: Currently, if we call this with an invalid tenantID or a tenant that already has a clerk org, we still create the clerk org. We should add a check for this.
func (t *TenantManagementService) CreateClerkOrganizationForTenant(ctx context.Context, tenantID uuid.UUID, creatorUserID string) (string, error) {
	if tenantID == uuid.Nil {
		return "", fmt.Errorf("tenant ID is nil")
	}
	if creatorUserID == "" {
		return "", fmt.Errorf("creator user ID is empty")
	}

	var clerkOrgName string

	//Initial check for valid tenant. This will be re-checked when associating, but if we pass in an invalid tenantID, we should fail early.
	err := t.tenantManagementStore.WithTenantManagementTx(ctx, func(tx storage.TenantManagementTx) error {
		tenant, err := t.tenantManagementRepository.GetTenantByID(tx, tenantID)
		if err != nil {
			return fmt.Errorf("failed to get tenant: %w", err)
		}
		if tenant == nil {
			return fmt.Errorf("tenant not found")
		}
		if tenant.ClerkOrganizationId != nil {
			return fmt.Errorf("tenant already has a clerk org")
		}
		clerkOrgName = tenant.Name
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("failed to create clerk org for tenant: %w", err)
	}

	comp := compensator.NewCompensator(1)
	defer func() {
		if err := comp.ExecuteRollbacks(ctx); err != nil {
			slog.Error("Error executing rollbacks", "error", err)
		}
	}()

	clerkOrgID, err := t.authService.CreateClerkOrganization(ctx, creatorUserID, tenantID, clerkOrgName)
	if err != nil {
		return "", fmt.Errorf("failed to create Clerk organization: %w", err)
	}
	comp.AddRollback(func(ctx context.Context) error {
		return t.authService.DeleteClerkOrganization(ctx, clerkOrgID)
	})

	err = t.associateTenantWithClerkOrgInternal(ctx, tenantID, clerkOrgID, comp)
	if err != nil {
		return "", fmt.Errorf("failed to associate tenant with clerk org: %w", err)
	}

	if err = t.authService.ClearUserCreateOrgPermission(ctx); err != nil {
		return "", fmt.Errorf("failed to clear creator user's create org permission: %w", err)
	}

	comp.SetSuccess()
	return clerkOrgID, nil
}
