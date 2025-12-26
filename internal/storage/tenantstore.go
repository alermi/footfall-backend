package storage

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type TenantTx interface {
	Gorm() *gorm.DB
}

type tenantTx struct{ db *gorm.DB }

func (t tenantTx) Gorm() *gorm.DB { return t.db }

// TenantStore owns transaction boundaries for a single tenant's schema/connection.
// It coordinates atomic workflows by running repository calls inside a tx.
type TenantStore struct {
	baseDB BaseDB
}

func NewTenantStore(baseDB BaseDB) (*TenantStore, error) {
	if baseDB.DB == nil {
		return nil, errors.New("baseDB.DB is nil")
	}
	return &TenantStore{baseDB: baseDB}, nil
}

func (ts *TenantStore) WithTenantTx(ctx context.Context, tenantID uuid.UUID, fn func(tx TenantTx) error) error {
	if tenantID == uuid.Nil {
		return errors.New("tenantID is nil")
	}
	if fn == nil {
		return errors.New("fn is nil")
	}

	tenantSchemaName, err := GetSchemaNameFromTenantID(tenantID)
	if err != nil {
		return err
	}

	return ts.baseDB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := setLocalSearchPath(tx, tenantSchemaName); err != nil {
			return err
		}
		return fn(tenantTx{db: tx.WithContext(ctx)})
	})
}

// WithTenantTxOnBaseTx sets tenant search_path on an existing transaction and returns a TenantTx view.
// This keeps "set search_path" and "TenantTx creation" in one place, even when the outer tx is owned elsewhere.
func (ts *TenantStore) WithTenantTxOnBaseTx(ctx context.Context, baseTx BaseTx, tenantID uuid.UUID, fn func(tx TenantTx) error) error {
	if tenantID == uuid.Nil {
		return errors.New("tenantID is nil")
	}
	if fn == nil {
		return errors.New("fn is nil")
	}

	if baseTx == nil || baseTx.Gorm() == nil {
		return errors.New("baseTx is nil or baseTx.Gorm() is nil")
	}

	tenantSchemaName, err := GetSchemaNameFromTenantID(tenantID)
	if err != nil {
		return err
	}

	tx := baseTx.Gorm().WithContext(ctx)
	if err := setLocalSearchPath(tx, tenantSchemaName); err != nil {
		return err
	}
	return fn(tenantTx{db: tx})
}
