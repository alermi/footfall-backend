package storage

import (
	"errors"
	"go-listen/internal/models"

	"github.com/google/uuid"
)

const CameraCredentialsFolderPath = "/cameraCredentials/"

type TenantSecrets interface {
	StoreCameraCredentials(p2pId, username, password string) error
	GetCameraCredentials(p2pId string) (models.CameraCredentials, error)
	DeleteCameraCredentials(p2pId string) error
}

type TenantSecretsFactory interface {
	ForTenant(tenantID uuid.UUID) (TenantSecrets, error)
}

type TenantSecretsStorageFactory struct {
	secretsStorage *SecretsStorage
}

func NewTenantSecretsStorageFactory(secretsStorage *SecretsStorage) (TenantSecretsFactory, error) {
	if secretsStorage == nil {
		return nil, errors.New("secretsStorage is required")
	}
	return &TenantSecretsStorageFactory{secretsStorage: secretsStorage}, nil
}

func (f *TenantSecretsStorageFactory) ForTenant(tenantID uuid.UUID) (TenantSecrets, error) {
	if tenantID == uuid.Nil {
		return nil, errors.New("tenantId is required")
	}
	return NewTenantSecretsStorage(f.secretsStorage, tenantID)
}

type TenantSecretsStorage struct {
	secretsStorage *SecretsStorage
	TenantId       uuid.UUID
}

func NewTenantSecretsStorage(secretsStorage *SecretsStorage, tenantId uuid.UUID) (*TenantSecretsStorage, error) {
	if tenantId == uuid.Nil {
		return nil, errors.New("tenantId is required")
	}
	if secretsStorage == nil {
		return nil, errors.New("secretsStorage is required")
	}
	return &TenantSecretsStorage{
		secretsStorage: secretsStorage,
		TenantId:       tenantId,
	}, nil
}

func (s *TenantSecretsStorage) StoreCameraCredentials(p2pId, username, password string) error {
	if p2pId == "" {
		return errors.New("p2pId is required")
	}
	if username == "" {
		return errors.New("username is required")
	}
	if password == "" {
		return errors.New("password is required")
	}
	path := "/" + s.TenantId.String() + CameraCredentialsFolderPath
	err := s.secretsStorage.createSecretFolder(p2pId, path)
	if err != nil {
		return err
	}

	//TODO: Check what happens if this already exists
	if err := s.secretsStorage.createSecret("username", username, path+p2pId); err != nil {
		return err
	}
	if err := s.secretsStorage.createSecret("password", password, path+p2pId); err != nil {
		return err
	}
	return nil
}

func (s *TenantSecretsStorage) GetCameraCredentials(p2pId string) (models.CameraCredentials, error) {
	if p2pId == "" {
		return models.CameraCredentials{}, errors.New("p2pId is required")
	}
	path := "/" + s.TenantId.String() + CameraCredentialsFolderPath
	username, err := s.secretsStorage.getSecret("username", path+p2pId)
	if err != nil {
		return models.CameraCredentials{}, err
	}
	password, err := s.secretsStorage.getSecret("password", path+p2pId)
	if err != nil {
		return models.CameraCredentials{}, err
	}
	return models.CameraCredentials{
		Username: username,
		Password: password,
	}, nil
}

func (s *TenantSecretsStorage) DeleteCameraCredentials(p2pId string) error {
	if p2pId == "" {
		return errors.New("p2pId is required")
	}
	path := "/" + s.TenantId.String() + CameraCredentialsFolderPath
	return s.secretsStorage.DeleteFolderByName(p2pId, path)
}
