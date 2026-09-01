package storage

import (
	"database/sql"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

// OpenPostgres opens a GORM connection with the same config production uses.
// SingularTable is required: the tenant table is named "tenant", not "tenants".
func OpenPostgres(dsn string) (*gorm.DB, error) {
	return gorm.Open(postgres.Open(dsn), &gorm.Config{
		NamingStrategy: schema.NamingStrategy{SingularTable: true},
	})
}

func OpenScopedDBToSchema(schemaName string, connString string) (*sql.DB, error) {
	cfg, err := pgx.ParseConfig(connString)
	if err != nil {
		return nil, err
	}

	cfg.RuntimeParams["search_path"] = pgx.Identifier{schemaName}.Sanitize() // every new connection starts here
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(1) // it's a migration job; tiny pool is fine
	return db, nil
}
