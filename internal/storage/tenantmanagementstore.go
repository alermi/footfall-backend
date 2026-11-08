package storage

import (
	"context"
	"errors"
	"github.com/alermi/footfall-backend/internal/constants"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type TenantManagementTx interface {
	Gorm() *gorm.DB
}

type tenantManagementTx struct{ db *gorm.DB }

func (t tenantManagementTx) Gorm() *gorm.DB { return t.db }

type TenantManagementStore struct {
	db                         BaseDB
	tenantManagementSchemaName string
}

func NewTenantManagementStore(db BaseDB, tenantManagementSchemaName string) (*TenantManagementStore, error) {
	if db.DB == nil {
		return nil, errors.New("db is nil")
	}
	//TODO: Validate base schema name
	return &TenantManagementStore{db: db, tenantManagementSchemaName: tenantManagementSchemaName}, nil
}

func (t *TenantManagementStore) WithTenantManagementTx(ctx context.Context, fn func(tx TenantManagementTx) error) error {
	if fn == nil {
		return errors.New("fn is nil")
	}
	return t.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := setLocalSearchPath(tx, t.tenantManagementSchemaName); err != nil {
			return err
		}
		return fn(tenantManagementTx{db: tx.WithContext(ctx)})
	})
}

func (t *TenantManagementStore) WithTenantManagementTxOnBaseTx(ctx context.Context, baseTx BaseTx, fn func(tx TenantManagementTx) error) error {
	if fn == nil {
		return errors.New("fn is nil")
	}
	if baseTx == nil || baseTx.Gorm() == nil {
		return errors.New("baseTx is nil or baseTx.Gorm() is nil")
	}

	tx := baseTx.Gorm().WithContext(ctx)
	if err := setLocalSearchPath(tx, t.tenantManagementSchemaName); err != nil {
		return err
	}
	return fn(tenantManagementTx{db: tx})
}

func (t *TenantManagementStore) GetTenantManagementSchemaName() string {
	return t.tenantManagementSchemaName
}

func GetSchemaNameFromTenantID(tenantID uuid.UUID) (string, error) {
	if tenantID == uuid.Nil {
		return "", errors.New("tenantID is nil")
	}
	return constants.TENANT_SCHEMA_PREFIX + tenantID.String(), nil
}
