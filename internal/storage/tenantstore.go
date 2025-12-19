package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

type BaseDB struct{ *gorm.DB }
type TenantTx struct{ *gorm.DB }

// TenantStore owns transaction boundaries for a single tenant's schema/connection.
// It coordinates atomic workflows by running repository calls inside a tx.
type TenantStore struct {
	baseDB BaseDB
}

func NewTenantStore(baseDB BaseDB) (*TenantStore, error) {
	if baseDB.DB == nil {
		return nil, errors.New("baseDB is nil")
	}
	return &TenantStore{baseDB: baseDB}, nil
}

func (ts *TenantStore) WithTenantTx(ctx context.Context, tenantID uuid.UUID, fn func(tx TenantTx) error) error {
	if tenantID == uuid.Nil {
		return errors.New("tenantID is nil")
	}

	tenantSchemaName, err := GetSchemaNameFromTenantID(tenantID)
	if err != nil {
		return err
	}

	return ts.baseDB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(fmt.Sprintf(`SET LOCAL search_path TO %s`, pq.QuoteIdentifier(tenantSchemaName))).Error; err != nil {
			return err
		}
		return fn(TenantTx{tx.WithContext(ctx)})
	})
}
