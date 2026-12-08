package service

import (
	"context"

	"github.com/alermi/footfall-backend/internal/auth"
	"github.com/alermi/footfall-backend/internal/camerastatus"
	"github.com/alermi/footfall-backend/internal/migrator"
	"github.com/alermi/footfall-backend/internal/storage"
)

type Dependencies struct {
	BaseStore                  *storage.BaseStore
	TenantStore                *storage.TenantStore
	TenantRepository           *storage.TenantRepository
	TenantManagementStore      *storage.TenantManagementStore
	TenantManagementRepository *storage.TenantManagementRepository
	SchemaManager              *storage.SchemaManager
	SecretsStorage             *storage.SecretsStorage
	ActivityFetcher            ActivityFetcher
	AuthService                auth.Service
	CameraStatusMapProvider    CameraStatusMapProvider
}

type Layer struct {
	TenantServiceFactory         *TenantServiceFactory
	TenantManagementService      *TenantManagementService
	CameraActivityServiceFactory *CameraActivityServiceFactory
}

func Bootstrap(ctx context.Context, deps Dependencies) (Layer, error) {
	dbMigrator := &migrator.DBMigrator{}

	tenantManagementService := NewTenantManagementService(deps.TenantManagementRepository,
		deps.TenantManagementStore,
		deps.SecretsStorage,
		deps.SchemaManager,
		dbMigrator,
		deps.BaseStore,
		deps.AuthService,
	)
	tenantSecretsFactory, err := storage.NewTenantSecretsStorageFactory(deps.SecretsStorage)
	if err != nil {
		return Layer{}, err
	}
	cameraActivityServiceFactory := NewCameraActivityServiceFactory(deps.TenantStore, deps.TenantRepository, tenantSecretsFactory)
	tenantServiceFactory := NewTenantServiceFactory(deps.TenantRepository,
		deps.TenantStore,
		tenantSecretsFactory,
		deps.ActivityFetcher,
		deps.CameraStatusMapProvider,
		cameraActivityServiceFactory,
	)

	return Layer{
		TenantServiceFactory:         tenantServiceFactory,
		TenantManagementService:      tenantManagementService,
		CameraActivityServiceFactory: cameraActivityServiceFactory,
	}, nil
}

func InitializeTestTenantManagementSchema(ctx context.Context) error {
	testStorageLayer, err := storage.BootstrapFromEnv(ctx)
	if err != nil {
		return err
	}
	defer testStorageLayer.Close()

	testServiceLayer, err := Bootstrap(ctx, Dependencies{
		AuthService:                auth.NewMockService(),
		BaseStore:                  testStorageLayer.BaseStore,
		TenantManagementRepository: testStorageLayer.TenantManagementRepository,
		TenantManagementStore:      testStorageLayer.TenantManagementStore,
		SecretsStorage:             testStorageLayer.SecretsStorage,
		SchemaManager:              testStorageLayer.SchemaManager,
		TenantRepository:           testStorageLayer.TenantRepository,
		TenantStore:                testStorageLayer.TenantStore,
		ActivityFetcher:            nil,
		CameraStatusMapProvider:    camerastatus.NewMap,
	})
	if err != nil {
		return err
	}

	return testServiceLayer.TenantManagementService.MigrateTenantManagementSchema(ctx)
}
