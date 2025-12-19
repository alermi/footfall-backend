package storage

import (
	"context"
	"errors"
	"go-listen/internal/constants"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type TenantManagementTx struct{ *gorm.DB }

type TenantManagementStore struct {
	db                         BaseDB
	tenantManagementSchemaName string
}

func NewTenantManagementStore(db BaseDB, tenantManagementSchemaName string) (*TenantManagementStore, error) {
	//TODO: Validate base schema name
	return &TenantManagementStore{
		db:                         db,
		tenantManagementSchemaName: tenantManagementSchemaName,
	}, nil
}

func (t *TenantManagementStore) WithTenantManagementTx(ctx context.Context, fn func(tx TenantManagementTx) error) error {
	return t.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`SET LOCAL search_path TO "` + t.tenantManagementSchemaName + `"`).Error; err != nil {
			return err
		}
		return fn(TenantManagementTx{tx.WithContext(ctx)})
	})
}

func (t *TenantManagementStore) GetTenantManagementSchemaName() string {
	return t.tenantManagementSchemaName
}

// TODO: Add null check
func GetSchemaNameFromTenantID(tenantID uuid.UUID) (string, error) {
	if tenantID == uuid.Nil {
		return "", errors.New("tenantID is nil")
	}
	return constants.TENANT_SCHEMA_PREFIX + tenantID.String(), nil
}
