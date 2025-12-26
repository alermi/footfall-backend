package storage

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

type BaseDB struct{ *gorm.DB }
type BaseTx interface {
	Gorm() *gorm.DB
}

type baseTx struct{ db *gorm.DB }

func (b baseTx) Gorm() *gorm.DB { return b.db }

// BaseStore owns transaction boundaries on the shared/base DB connection (no tenant search_path).
type BaseStore struct {
	baseDB BaseDB
}

func NewBaseStore(baseDB BaseDB) (*BaseStore, error) {
	if baseDB.DB == nil {
		return nil, errors.New("baseDB.DB is nil")
	}
	return &BaseStore{baseDB: baseDB}, nil
}

func (bs *BaseStore) WithTx(ctx context.Context, fn func(tx BaseTx) error) error {
	if fn == nil {
		return errors.New("fn is nil")
	}
	return bs.baseDB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(baseTx{db: tx.WithContext(ctx)})
	})
}
