package service

import (
	"context"
	"errors"
	"fmt"
	"go-listen/internal/cameraactivity"
	"go-listen/internal/models"
	"go-listen/internal/storage"
	"log/slog"

	"cloud.google.com/go/civil"
	"github.com/google/uuid"
)

type TenantServiceFactory struct {
	tenantRepository     *storage.TenantRepository
	tenantStore          *storage.TenantStore
	tenantSecretsFactory storage.TenantSecretsFactory
	deviceCommunicator   cameraactivity.DeviceCommunicator
}

func NewTenantServiceFactory(
	tenantRepository *storage.TenantRepository,
	tenantStore *storage.TenantStore,
	tenantSecretsFactory storage.TenantSecretsFactory,
	deviceCommunicator cameraactivity.DeviceCommunicator,
) *TenantServiceFactory {
	return &TenantServiceFactory{
		tenantRepository:     tenantRepository,
		tenantStore:          tenantStore,
		tenantSecretsFactory: tenantSecretsFactory,
		deviceCommunicator:   deviceCommunicator,
	}
}

func (s *TenantServiceFactory) ForTenant(tenantID uuid.UUID) (*TenantService, error) {
	if tenantID == uuid.Nil {
		return nil, errors.New("tenantID is nil")
	}
	tenantSecrets, err := s.tenantSecretsFactory.ForTenant(tenantID)
	if err != nil {
		return nil, fmt.Errorf("failed to create a tenant secrets struct: %w", err)
	}
	activityManager := NewCameraActivityService(tenantID, s.tenantStore, s.tenantRepository, tenantSecrets)
	return &TenantService{
		tenantID:           tenantID,
		tenantRepository:   s.tenantRepository,
		tenantStore:        s.tenantStore,
		tenantSecrets:      tenantSecrets,
		deviceCommunicator: s.deviceCommunicator,
		activityManager:    activityManager,
	}, nil
}

type TenantService struct {
	tenantID           uuid.UUID
	tenantRepository   *storage.TenantRepository
	tenantStore        *storage.TenantStore
	tenantSecrets      storage.TenantSecrets
	deviceCommunicator cameraactivity.DeviceCommunicator
	activityManager    *CameraActivityService
}

func (ts *TenantService) GetAllCameraGroups(ctx context.Context) ([]models.CameraGrouping, error) {
	var groupings []models.CameraGrouping

	if err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		var err error
		groupings, err = ts.tenantRepository.GetAllCameraGroups(tx)
		if err != nil {
			return err
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return groupings, nil
}

func (ts *TenantService) GetAllCameraDailyCrossCountsInRange(ctx context.Context, queryStartDate civil.Date, queryEndDate civil.Date) ([]models.CameraDailyCrossCount, error) {
	var crossCounts []models.CameraDailyCrossCount

	if err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		var err error
		crossCounts, err = ts.tenantRepository.GetAllCameraDailyCrossCountsInRange(tx, queryStartDate, queryEndDate)
		if err != nil {
			return err
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return crossCounts, nil
}

func (ts *TenantService) GetCameraDailyCrossCountsInRange(ctx context.Context, cameraID uint, startDate civil.Date, endDate civil.Date, crossType models.CrossType, detectionType models.DetectionType) ([]models.CameraDailyCrossCount, error) {
	return ts.activityManager.GetCameraDailyCrossCountsInRange(ctx, cameraID, startDate, endDate, crossType, detectionType)
}

func (ts *TenantService) CreateCameraGrouping(ctx context.Context, name string) (*models.CameraGrouping, error) {
	var cameraGrouping *models.CameraGrouping
	err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		cameraGrouping = &models.CameraGrouping{
			Name: name,
		}
		err := ts.tenantRepository.InsertCameraGrouping(tx, cameraGrouping)
		if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return cameraGrouping, nil
}

type CameraConfig struct {
	P2pId            string
	Port             int
	CameraGroupingId uint
	DdnsIdServerAddr string
	P2pType          string
	OemType          string
	Protocol         string
}

type CameraCredentials struct {
	Username string
	Password string
}

// TODO: Add roll back on errors
func (ts *TenantService) CreateCamera(ctx context.Context, credentials CameraCredentials, config CameraConfig, shouldCheckCameraConnection bool) error {
	camera := &models.Camera{
		P2pId:            config.P2pId,
		Port:             config.Port,
		CameraGroupingId: config.CameraGroupingId,
		DdnsIdServerAddr: config.DdnsIdServerAddr,
		P2pType:          config.P2pType,
		OemType:          config.OemType,
		Protocol:         config.Protocol,
	}
	if shouldCheckCameraConnection {
		err := checkCameraConnection(ctx, ts.deviceCommunicator, camera, credentials)
		if err != nil {
			//TODO: Need a way to distinguish between returned connection errors vs storing errors when writing back to response
			slog.Error("Error connecting to camera", "error", err)
			return err
		}
		slog.Info("Camera connection successful, storing camera...")
	}

	err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		return ts.tenantRepository.InsertCamera(tx, camera)
	})

	if err != nil {
		slog.Error("Error inserting camera", "error", err)
		return err
	}

	//TODO: Probably insert or OVERWRITE the credentials if it already exists
	err = ts.tenantSecrets.StoreCameraCredentials(config.P2pId, credentials.Username, credentials.Password)
	if err != nil {
		//TODO: Roll back camera insertion if this fails
		//TODO: Make sure we are separating tenants in secrets storage so that they cannot
		// overwrite each other's credentials
		slog.Error("Error storing camera credentials", "error", err)
		return err
	}

	return nil
}

// TODO: Change this. This will definitely cause issues if the scheduled task starts running between this and the initialize call or another call gets made
func checkCameraConnection(ctx context.Context, deviceCommunicator cameraactivity.DeviceCommunicator, camera *models.Camera, credentials CameraCredentials) error {
	//TODO: Test what happens when this is called as the communicator is being used or two requets at the same time

	cameraHandler, err := cameraactivity.NewCameraActivityClient(ctx, camera, deviceCommunicator)
	if err != nil {
		return fmt.Errorf("error while creating a new camera activity client: %w", err)
	}
	defer cameraHandler.DestroyDevice(ctx)
	err = cameraHandler.Connect(ctx, credentials.Username, credentials.Password)
	if err != nil {
		slog.Error("Error on camera connect", "error", err)
		return err
	}
	defer cameraHandler.Disconnect(ctx)
	slog.Info("Camera connection successful")
	return nil
}

func (ts *TenantService) GetCameraById(ctx context.Context, cameraID uint) (*models.Camera, error) {
	var camera *models.Camera
	if err := ts.tenantStore.WithTenantTx(ctx, ts.tenantID, func(tx storage.TenantTx) error {
		var err error
		camera, err = ts.tenantRepository.GetCameraById(tx, cameraID)
		return err
	}); err != nil {
		return nil, err
	}
	return camera, nil
}

func (ts *TenantService) FillMissingCCActivity(ctx context.Context, cameraID uint, startDate civil.Date, endDate civil.Date, detectionType models.DetectionType) error {
	camera, err := ts.GetCameraById(ctx, cameraID)
	if err != nil {
		return err
	}
	cameraHandler, err := cameraactivity.NewCameraActivityClient(ctx, camera, ts.deviceCommunicator)
	if err != nil {
		return err
	}
	defer cameraHandler.DestroyDevice(ctx)
	return ts.activityManager.FillMissingCCActivity(ctx, cameraHandler, startDate, endDate, detectionType)
}
