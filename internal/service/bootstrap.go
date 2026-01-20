package service

import (
	"context"
	"go-listen/internal/auth"
	"go-listen/internal/cameraclient"
	"go-listen/internal/storage"
)

type ServiceDependencies struct {
	BaseStore                  *storage.BaseStore
	TenantStore                *storage.TenantStore
	TenantRepository           *storage.TenantRepository
	TenantManagementStore      *storage.TenantManagementStore
	TenantManagementRepository *storage.TenantManagementRepository
	SchemaManager              *storage.SchemaManager
	SecretsStorage             *storage.SecretsStorage
	DeviceCommunicator         cameraclient.DeviceCommunicator
	AuthService                auth.AuthService
}

type ServiceLayer struct {
	TenantServiceFactory    *TenantServiceFactory
	TenantManagementService *TenantManagementService
}

func BootstrapServiceLayer(ctx context.Context, deps ServiceDependencies) (ServiceLayer, error) {
	tenantManagementService := NewTenantManagementService(deps.TenantManagementRepository, deps.TenantManagementStore, deps.SecretsStorage, deps.SchemaManager, deps.TenantRepository, deps.TenantStore, deps.BaseStore, deps.AuthService)
	tenantSecretsFactory, err := storage.NewTenantSecretsStorageFactory(deps.SecretsStorage)
	if err != nil {
		return ServiceLayer{}, err
	}
	tenantServiceFactory := NewTenantServiceFactory(deps.TenantRepository, deps.TenantStore, tenantSecretsFactory, deps.DeviceCommunicator)

	return ServiceLayer{TenantServiceFactory: tenantServiceFactory, TenantManagementService: tenantManagementService}, nil
}

func InitializeTestTenantManagementSchema(ctx context.Context) error {
	testStorageLayer, err := storage.BootstrapTestStorageLayer(ctx)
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
		DeviceCommunicator:         nil,
	})
	if err != nil {
		return err
	}

	return testServiceLayer.TenantManagementService.InitializeTenantManagementSchema(ctx)
}
