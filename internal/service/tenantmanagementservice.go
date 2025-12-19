package service

import (
	"context"
	"fmt"
	"go-listen/internal/constants"
	"go-listen/internal/models"
	"go-listen/internal/storage"
	"log/slog"
	"strings"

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

// TODO: If any of these operations fail, we should rollback the changes made so far.
func (t *TenantManagementService) InitializeTenant(ctx context.Context, tenantName string) (*models.Tenant, error) {
	var tenant *models.Tenant
	err := t.tenantManagementStore.WithTenantManagementTx(ctx, func(tx storage.TenantManagementTx) error {
		var err error
		tenant, err = t.tenantManagementRepository.CreateTenant(tx, tenantName)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create tenant: %w", err)
	}

	tenantId := tenant.ID

	err = t.secretsStorage.CreateTenantFolder(tenantId)
	if err != nil {
		return nil, fmt.Errorf("failed to create tenant secrets folder: %w", err)
	}

	if err := t.initializeTenantSchema(ctx, tenantId); err != nil {
		return nil, fmt.Errorf("failed to initialize tenant schema: %w", err)
	}

	return tenant, nil
}

func (t *TenantManagementService) initializeTenantSchema(ctx context.Context, tenantID uuid.UUID) error {
	tenantSchemaName, err := storage.GetSchemaNameFromTenantID(tenantID)
	if err != nil {
		return err
	}

	//TODO: Find a better way to handle migrations
	// This is a temporary solution to ensure the tenant database is initialized.
	return t.baseStore.WithTx(ctx, func(tx storage.BaseTx) error {
		if err := t.schemaManager.CreateSchemaWithExecutor(tx.Gorm(), tenantSchemaName); err != nil {
			return err
		}
		return t.tenantStore.WithTenantTxOnBaseTx(ctx, tx, tenantID, func(tenantTx storage.TenantTx) error {
			return t.tenantRepository.MigrateTenantSchema(tenantTx)
		})
	})
}

// TODO: Delete, switch to another tool
func (t *TenantManagementService) MigrateTenantSchema(ctx context.Context, tenantID uuid.UUID) error {
	return t.tenantStore.WithTenantTx(ctx, tenantID, func(tx storage.TenantTx) error {
		return t.tenantRepository.MigrateTenantSchema(tx)
	})
}

// TODO: Roll back schema creation if migration fails
// TODO: Probably move out of here, into a separate flow
func (t *TenantManagementService) InitializeTenantManagementSchema(ctx context.Context) error {
	// MAKE SURE that we are not taking user input and passing it to this function.
	// This function does not sanitize the schema name. It is the responsibility of the caller to sanitize the schema name.
	err := t.schemaManager.CreateSchema(t.tenantManagementStore.GetTenantManagementSchemaName())
	if err != nil {
		return err
	}

	return t.MigrateTenantManagementSchema(ctx)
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

func (t *TenantManagementService) SetClerkOrgID(ctx context.Context, tenantID uuid.UUID, clerkOrgID string) error {
	return t.tenantManagementStore.WithTenantManagementTx(ctx, func(tx storage.TenantManagementTx) error {
		return t.tenantManagementRepository.SetClerkOrgID(tx, tenantID, clerkOrgID)
	})
}
