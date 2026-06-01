package storage

import (
	"context"
	"database/sql"
	"fmt"
	"go-listen/internal/config"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

type StorageDependencies struct {
	DBConfig                   config.DatabaseConfig
	AppConfig                  config.AppConfig
	InfisicalConfig            config.InfisicalConfig
	TenantManagementSchemaName string
}

type StorageLayer struct {
	sqlDB                      *sql.DB
	BaseStore                  *BaseStore
	TenantStore                *TenantStore
	TenantRepository           *TenantRepository
	TenantManagementStore      *TenantManagementStore
	TenantManagementRepository *TenantManagementRepository
	SchemaManager              *SchemaManager
	SecretsStorage             *SecretsStorage
}

func (s *StorageLayer) Close() error {
	return s.sqlDB.Close()
}

func BootstrapStorageLayer(ctx context.Context, deps StorageDependencies) (StorageLayer, error) {
	db, err := gorm.Open(postgres.Open(deps.DBConfig.DSN), &gorm.Config{
		NamingStrategy: schema.NamingStrategy{
			SingularTable: true,
		},
	})
	if err != nil {
		return StorageLayer{}, fmt.Errorf("could not create gorm connection: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return StorageLayer{}, fmt.Errorf("could not get underlying database connection: %v", err)
	}
	sqlDB.SetConnMaxLifetime(time.Hour)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(100)

	baseDB := BaseDB{DB: db}
	baseStore, err := NewBaseStore(baseDB)
	if err != nil {
		sqlDB.Close()
		return StorageLayer{}, fmt.Errorf("could not create base store: %v", err)
	}
	tenantRepository := &TenantRepository{}
	tenantStore, err := NewTenantStore(baseDB)
	if err != nil {
		sqlDB.Close()
		return StorageLayer{}, fmt.Errorf("could not create tenant store: %v", err)
	}

	tenantManagementRepository := &TenantManagementRepository{}
	tenantManagementStore, err := NewTenantManagementStore(baseDB, deps.TenantManagementSchemaName)
	if err != nil {
		sqlDB.Close()
		return StorageLayer{}, fmt.Errorf("could not create tenant management store: %v", err)
	}

	schemaManager, err := NewSchemaManager(baseDB, deps.AppConfig.DevMode)
	if err != nil {
		sqlDB.Close()
		return StorageLayer{}, fmt.Errorf("could not create schema manager: %v", err)
	}
	secretsStorage, err := NewSecretsStorage(ctx, deps.InfisicalConfig)
	if err != nil {
		sqlDB.Close()
		return StorageLayer{}, fmt.Errorf("could not create secrets storage: %v", err)
	}

	return StorageLayer{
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

func BootstrapStorageLayerFromEnv(ctx context.Context) (StorageLayer, error) {
	dbConfig, err := config.LoadDatabaseConfig()
	if err != nil {
		return StorageLayer{}, err
	}
	infisicalConfig, err := config.LoadInfisicalConfig()
	if err != nil {
		return StorageLayer{}, err
	}
	appConfig, err := config.LoadAppConfig()
	if err != nil {
		return StorageLayer{}, err
	}
	return BootstrapStorageLayer(ctx, StorageDependencies{
		DBConfig:                   dbConfig,
		AppConfig:                  appConfig,
		InfisicalConfig:            infisicalConfig,
		TenantManagementSchemaName: appConfig.TenantManagementSchemaName,
	})
}
