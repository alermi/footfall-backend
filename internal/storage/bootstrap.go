package storage

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/alermi/footfall-backend/internal/config"
)

type Dependencies struct {
	DBConfig                   config.DatabaseConfig
	AppConfig                  config.AppConfig
	InfisicalConfig            config.InfisicalConfig
	TenantManagementSchemaName string
}

type Layer struct {
	sqlDB                      *sql.DB
	BaseStore                  *BaseStore
	TenantStore                *TenantStore
	TenantRepository           *TenantRepository
	TenantManagementStore      *TenantManagementStore
	TenantManagementRepository *TenantManagementRepository
	SchemaManager              *SchemaManager
	SecretsStorage             *SecretsStorage
}

func (s *Layer) Close() error {
	return s.sqlDB.Close()
}

func Bootstrap(ctx context.Context, deps Dependencies) (Layer, error) {
	db, err := OpenPostgres(deps.DBConfig.DSN)
	if err != nil {
		return Layer{}, fmt.Errorf("could not create gorm connection: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return Layer{}, fmt.Errorf("could not get underlying database connection: %v", err)
	}
	sqlDB.SetConnMaxLifetime(time.Hour)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(100)

	baseDB := BaseDB{DB: db}
	baseStore, err := NewBaseStore(baseDB)
	if err != nil {
		sqlDB.Close()
		return Layer{}, fmt.Errorf("could not create base store: %v", err)
	}
	tenantRepository := &TenantRepository{}
	tenantStore, err := NewTenantStore(baseDB)
	if err != nil {
		sqlDB.Close()
		return Layer{}, fmt.Errorf("could not create tenant store: %v", err)
	}

	tenantManagementRepository := &TenantManagementRepository{}
	tenantManagementStore, err := NewTenantManagementStore(baseDB, deps.TenantManagementSchemaName)
	if err != nil {
		sqlDB.Close()
		return Layer{}, fmt.Errorf("could not create tenant management store: %v", err)
	}

	schemaManager, err := NewSchemaManager(baseDB, deps.AppConfig.DevMode)
	if err != nil {
		sqlDB.Close()
		return Layer{}, fmt.Errorf("could not create schema manager: %v", err)
	}
	secretsStorage, err := NewSecretsStorage(ctx, deps.InfisicalConfig)
	if err != nil {
		sqlDB.Close()
		return Layer{}, fmt.Errorf("could not create secrets storage: %v", err)
	}

	return Layer{
		sqlDB:                      sqlDB,
		BaseStore:                  baseStore,
		TenantStore:                tenantStore,
		TenantRepository:           tenantRepository,
		TenantManagementStore:      tenantManagementStore,
		TenantManagementRepository: tenantManagementRepository,
		SchemaManager:              schemaManager,
		SecretsStorage:             secretsStorage,
	}, nil
}

func BootstrapFromEnv(ctx context.Context) (Layer, error) {
	dbConfig, err := config.LoadDatabaseConfig()
	if err != nil {
		return Layer{}, err
	}
	infisicalConfig, err := config.LoadInfisicalConfig()
	if err != nil {
		return Layer{}, err
	}
	appConfig := config.LoadAppConfig()

	return Bootstrap(ctx, Dependencies{
		DBConfig:                   dbConfig,
		AppConfig:                  appConfig,
		InfisicalConfig:            infisicalConfig,
		TenantManagementSchemaName: appConfig.TenantManagementSchemaName,
	})
}
