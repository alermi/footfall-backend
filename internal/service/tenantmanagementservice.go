package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/alermi/footfall-backend/internal/auth"
	"github.com/alermi/footfall-backend/internal/compensator"
	"github.com/alermi/footfall-backend/internal/constants"
	"github.com/alermi/footfall-backend/internal/models"
	"github.com/alermi/footfall-backend/internal/storage"
)

type dbMigrator interface {
	MigrateTenantSchema(ctx context.Context, tenantID uuid.UUID) error
	MigrateTenantManagementSchema(ctx context.Context, schemaName string) error
}

// secretsFolderStore owns the lifecycle of a tenant's folder in the secrets store. It is the
// account-wide slice of storage.SecretsStorage, distinct from storage.TenantSecrets, which reads
// and writes credentials inside a folder that already exists.
type secretsFolderStore interface {
	CreateTenantFolder(tenantID uuid.UUID) error
	DeleteTenantFolder(tenantID uuid.UUID) error
}

type tenantManagementRepository interface {
	CreateTenant(tx storage.TenantManagementTx, tenantID uuid.UUID, tenantName string) (*models.Tenant, error)
	Tenants(tx storage.TenantManagementTx) ([]models.Tenant, error)
	TenantByID(tx storage.TenantManagementTx, tenantID uuid.UUID) (*models.Tenant, error)
	TenantByClerkOrgID(tx storage.TenantManagementTx, clerkOrgID string) (*models.Tenant, error)
	ClerkOrgIDByTenantID(tx storage.TenantManagementTx, tenantID uuid.UUID) (string, error)
	ClerkOrgIDByTenantIDForUpdate(tx storage.TenantManagementTx, tenantID uuid.UUID) (string, error)
	CheckIfTenantExists(tx storage.TenantManagementTx, tenantID uuid.UUID) (bool, error)
	SetClerkOrgID(tx storage.TenantManagementTx, tenantID uuid.UUID, clerkOrgID string) error
	ClearClerkOrgID(tx storage.TenantManagementTx, tenantID uuid.UUID) error
	InitialInviteIDForUpdate(tx storage.TenantManagementTx, tenantID uuid.UUID) (string, error)
	SetInitialInviteID(tx storage.TenantManagementTx, tenantID uuid.UUID, invitationID string) error
	ClearInitialInviteID(tx storage.TenantManagementTx, tenantID uuid.UUID) error
}

var _ tenantManagementRepository = (*storage.TenantManagementRepository)(nil)

var (
	ErrInitialInviteAlreadyExists = errors.New("initial invite already exists")
	ErrInitialInviteNotFound      = errors.New("initial invite not found")
)

type TenantManagementService struct {
	tenantManagementRepository tenantManagementRepository
	tenantManagementStore      *storage.TenantManagementStore
	secretsFolderStore         secretsFolderStore
	schemaManager              *storage.SchemaManager
	dbMigrator                 dbMigrator
	baseStore                  *storage.BaseStore
	authService                auth.Service
}

func NewTenantManagementService(
	tenantManagementRepository tenantManagementRepository,
	tenantManagementStore *storage.TenantManagementStore,
	secretsFolderStore secretsFolderStore,
	schemaManager *storage.SchemaManager,
	dbMigrator dbMigrator,
	baseStore *storage.BaseStore,
	authService auth.Service,
) *TenantManagementService {
	return &TenantManagementService{
		tenantManagementRepository: tenantManagementRepository,
		tenantManagementStore:      tenantManagementStore,
		secretsFolderStore:         secretsFolderStore,
		schemaManager:              schemaManager,
		dbMigrator:                 dbMigrator,
		baseStore:                  baseStore,
		authService:                authService,
	}
}

func (t *TenantManagementService) CreateTenant(ctx context.Context, tenantName string) (*models.Tenant, error) {
	if tenantName == "" {
		return nil, fmt.Errorf("tenant name is empty")
	}
	comp := compensator.New(2)
	defer func() {
		if err := comp.ExecuteRollbacks(ctx); err != nil {
			slog.Error("Error executing rollbacks", "error", err)
		}
	}()

	tenantID := uuid.New()
	tenantSchemaName, err := t.createTenantSchema(ctx, tenantID)
	if err != nil {
		return nil, fmt.Errorf("failed to create tenant schema: %w", err)
	}
	comp.AddRollback(func(rollbackCtx context.Context) error {
		return t.schemaManager.OrphanSchema(tenantSchemaName)
	})

	err = t.secretsFolderStore.CreateTenantFolder(tenantID)
	if err != nil {
		return nil, fmt.Errorf("failed to create tenant secrets folder: %w", err)
	}
	comp.AddRollback(func(rollbackCtx context.Context) error {
		//TODO: Make this take in a context
		return t.secretsFolderStore.DeleteTenantFolder(tenantID)
	})

	tenant, err := t.createTenantEntry(ctx, tenantID, tenantName)
	if err != nil {
		return nil, fmt.Errorf("failed to create tenant entry: %w", err)
	}

	comp.SetSuccess()
	return tenant, nil
}

func (t *TenantManagementService) createTenantSchema(ctx context.Context, tenantID uuid.UUID) (string, error) {
	comp := compensator.New(1)
	defer func() {
		if err := comp.ExecuteRollbacks(ctx); err != nil {
			slog.Error("Error executing rollbacks", "error", err)
		}
	}()

	tenantSchemaName, err := storage.SchemaNameFromTenantID(tenantID)
	if err != nil {
		return "", err
	}
	if err := t.baseStore.WithTx(ctx, func(tx storage.BaseTx) error {
		return t.schemaManager.CreateSchemaWithExecutor(tx.Gorm(), tenantSchemaName)
	}); err != nil {
		return "", err
	}
	comp.AddRollback(func(rollbackCtx context.Context) error {
		return t.schemaManager.OrphanSchema(tenantSchemaName)
	})

	err = t.dbMigrator.MigrateTenantSchema(ctx, tenantID)
	if err != nil {
		return "", err
	}
	comp.SetSuccess()
	return tenantSchemaName, nil
}

func (t *TenantManagementService) createTenantEntry(ctx context.Context, tenantID uuid.UUID, tenantName string) (*models.Tenant, error) {
	var tenant *models.Tenant
	if err := t.baseStore.WithTx(ctx, func(tx storage.BaseTx) error {
		return t.tenantManagementStore.WithTenantManagementTxOnBaseTx(ctx, tx, func(tx storage.TenantManagementTx) error {
			var err error
			tenant, err = t.tenantManagementRepository.CreateTenant(tx, tenantID, tenantName)
			if err != nil {
				return err
			}
			return nil
		})
	}); err != nil {
		return nil, err
	}
	return tenant, nil
}

func (t *TenantManagementService) MigrateTenantSchema(ctx context.Context, tenantID uuid.UUID) error {
	return t.dbMigrator.MigrateTenantSchema(ctx, tenantID)
}

// MigrateTenantManagementSchema brings the tenant management schema up to date, creating it first if
// it is not there yet. A tenant schema is always created as part of tenant creation, so migrating one
// can assume it exists; nothing plays that role for this schema, so migrating it has to be self
// sufficient or the order in which the db commands run becomes load bearing.
//
// The schema is committed before the migrator runs, because goose opens its own connection and cannot
// see a schema that exists only inside an uncommitted transaction. A failed migration therefore leaves
// the schema behind, which is why finding one already there is not an error: re-running this is how
// you recover.
func (t *TenantManagementService) MigrateTenantManagementSchema(ctx context.Context) error {
	schemaName := t.tenantManagementStore.TenantManagementSchemaName()
	exists, err := t.schemaManager.CheckSchemaExists(schemaName)
	if err != nil {
		return fmt.Errorf("could not check whether the tenant management schema exists: %w", err)
	}
	if !exists {
		if err := t.baseStore.WithTx(ctx, func(tx storage.BaseTx) error {
			return t.schemaManager.CreateSchemaWithExecutor(tx.Gorm(), schemaName)
		}); err != nil {
			return fmt.Errorf("could not create the tenant management schema: %w", err)
		}
	}
	return t.dbMigrator.MigrateTenantManagementSchema(ctx, schemaName)
}

func (t *TenantManagementService) TenantSchemas() ([]string, error) {
	return t.schemasWithPrefix(constants.TenantSchemaPrefix)
}

// OrphanedTenantSchemas returns the tenant schemas that a failed creation renamed out of the
// way. They are disjoint from TenantSchemas, which only matches the live tenant_ prefix.
func (t *TenantManagementService) OrphanedTenantSchemas() ([]string, error) {
	return t.schemasWithPrefix(constants.OrphanedTenantSchemaPrefix + constants.TenantSchemaPrefix)
}

func (t *TenantManagementService) schemasWithPrefix(prefix string) ([]string, error) {
	schemas, err := t.schemaManager.Schemas()
	if err != nil {
		slog.Error("Error getting all schemas", "error", err)
		return nil, err
	}
	matchingSchemas := make([]string, 0)
	for _, schema := range schemas {
		if strings.HasPrefix(schema, prefix) {
			matchingSchemas = append(matchingSchemas, schema)
		}
	}
	return matchingSchemas, nil
}

func (t *TenantManagementService) Tenants(ctx context.Context) ([]models.Tenant, error) {
	var tenants []models.Tenant
	if err := t.tenantManagementStore.WithTenantManagementTx(ctx, func(tx storage.TenantManagementTx) error {
		var err error
		tenants, err = t.tenantManagementRepository.Tenants(tx)
		return err
	}); err != nil {
		slog.Error("Error fetching all tenants", "error", err)
		return nil, err
	}
	return tenants, nil
}

func (t *TenantManagementService) TenantByClerkOrgID(ctx context.Context, clerkOrgID string) (*models.Tenant, error) {
	var tenant *models.Tenant
	if err := t.tenantManagementStore.WithTenantManagementTx(ctx, func(tx storage.TenantManagementTx) error {
		var err error
		tenant, err = t.tenantManagementRepository.TenantByClerkOrgID(tx, clerkOrgID)
		return err
	}); err != nil {
		slog.Error("Error fetching tenant by clerk id", "error", err)
		return nil, err
	}
	return tenant, nil
}

func (t *TenantManagementService) ClerkOrgIDByTenantID(ctx context.Context, tenantID uuid.UUID) (string, error) {
	var clerkOrgID string
	if err := t.tenantManagementStore.WithTenantManagementTx(ctx, func(tx storage.TenantManagementTx) error {
		var err error
		clerkOrgID, err = t.tenantManagementRepository.ClerkOrgIDByTenantID(tx, tenantID)
		return err
	}); err != nil {
		// Any caller can send an unknown tenant ID, so logging that at Error would let clients flood the level.
		if !errors.Is(err, storage.ErrTenantNotFound) {
			slog.Error("Error fetching clerk id by tenant id", "error", err)
		}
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
		currTenantClerkOrgID, err := t.tenantManagementRepository.ClerkOrgIDByTenantIDForUpdate(tx, tenantID)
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
	comp := compensator.New(2)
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
	comp := compensator.New(1)
	defer func() {
		if err := comp.ExecuteRollbacks(ctx); err != nil {
			slog.Error("Error executing rollbacks", "error", err)
		}
	}()

	err := t.tenantManagementStore.WithTenantManagementTx(ctx, func(tx storage.TenantManagementTx) error {
		initialInviteID, err := t.tenantManagementRepository.InitialInviteIDForUpdate(tx, tenantID)
		if err != nil {
			return fmt.Errorf("failed to get status of initial invite: %w", err)
		}
		if initialInviteID != "" {
			return ErrInitialInviteAlreadyExists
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

	comp := compensator.New(1)
	defer func() {
		if err := comp.ExecuteRollbacks(ctx); err != nil {
			slog.Error("Error executing rollbacks", "error", err)
		}
	}()
	err := t.tenantManagementStore.WithTenantManagementTx(ctx, func(tx storage.TenantManagementTx) error {
		initialInviteID, err := t.tenantManagementRepository.InitialInviteIDForUpdate(tx, tenantID)
		if err != nil {
			return fmt.Errorf("failed to get status of initial invite: %w", err)
		}
		if initialInviteID == "" {
			return ErrInitialInviteNotFound
		}
		if err = t.tenantManagementRepository.ClearInitialInviteID(tx, tenantID); err != nil {
			return fmt.Errorf("failed to clear initial invite ID: %w", err)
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
		tenant, err := t.tenantManagementRepository.TenantByID(tx, tenantID)
		if err != nil {
			return fmt.Errorf("failed to get tenant: %w", err)
		}
		if tenant == nil {
			return fmt.Errorf("tenant not found")
		}
		if tenant.ClerkOrganizationID != nil {
			return fmt.Errorf("tenant already has a clerk org")
		}
		clerkOrgName = tenant.Name
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("failed to create clerk org for tenant: %w", err)
	}

	comp := compensator.New(1)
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
