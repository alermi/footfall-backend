package service

import (
	"context"
	"github.com/alermi/footfall-backend/internal/auth"
	"github.com/alermi/footfall-backend/internal/camerastatus"
	"github.com/alermi/footfall-backend/internal/migrator"
	"github.com/alermi/footfall-backend/internal/storage"
)

type ServiceDependencies struct {
	BaseStore                  *storage.BaseStore
	TenantStore                *storage.TenantStore
	TenantRepository           *storage.TenantRepository
	TenantManagementStore      *storage.TenantManagementStore
	TenantManagementRepository *storage.TenantManagementRepository
	SchemaManager              *storage.SchemaManager
	SecretsStorage             *storage.SecretsStorage
	ActivityFetcher            ActivityFetcher
	AuthService                auth.AuthService
	CameraStatusMapProvider    CameraStatusMapProvider
}

type ServiceLayer struct {
	TenantServiceFactory         *TenantServiceFactory
	TenantManagementService      *TenantManagementService
	CameraActivityServiceFactory *CameraActivityServiceFactory
}

func BootstrapServiceLayer(ctx context.Context, deps ServiceDependencies) (ServiceLayer, error) {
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
		return ServiceLayer{}, err
	}
	cameraActivityServiceFactory := NewCameraActivityServiceFactory(deps.TenantStore, deps.TenantRepository, tenantSecretsFactory)
	tenantServiceFactory := NewTenantServiceFactory(deps.TenantRepository,
		deps.TenantStore,
		tenantSecretsFactory,
		deps.ActivityFetcher,
		deps.CameraStatusMapProvider,
		cameraActivityServiceFactory,
	)

	return ServiceLayer{
		TenantServiceFactory:         tenantServiceFactory,
		TenantManagementService:      tenantManagementService,
		CameraActivityServiceFactory: cameraActivityServiceFactory,
	}, nil
}

func InitializeTestTenantManagementSchema(ctx context.Context) error {
	testStorageLayer, err := storage.BootstrapStorageLayerFromEnv(ctx)
	if err != nil {
		return err
	}
	defer testStorageLayer.Close()

	testServiceLayer, err := BootstrapServiceLayer(ctx, ServiceDependencies{
		AuthService:                auth.NewMockAuthService(),
		BaseStore:                  testStorageLayer.BaseStore,
		TenantManagementRepository: testStorageLayer.TenantManagementRepository,
		TenantManagementStore:      testStorageLayer.TenantManagementStore,
		SecretsStorage:             testStorageLayer.SecretsStorage,
		SchemaManager:              testStorageLayer.SchemaManager,
		TenantRepository:           testStorageLayer.TenantRepository,
		TenantStore:                testStorageLayer.TenantStore,
		ActivityFetcher:            nil,
		CameraStatusMapProvider:    camerastatus.NewCameraStatusMap,
	})
	if err != nil {
		return err
	}

	return testServiceLayer.TenantManagementService.MigrateTenantManagementSchema(ctx)
}
