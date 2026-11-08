package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/alermi/footfall-backend/internal/models"
	"log/slog"

	"github.com/google/uuid"
)

type TenantSecrets interface {
	StoreCameraCredentials(p2pId string, credentials models.CameraCredentials) error
	GetCameraCredentials(p2pId string) (models.CameraCredentials, error)
	UpdateCameraCredentials(p2pId string, credentials models.CameraCredentials) error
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

func (s *TenantSecretsStorage) StoreCameraCredentials(p2pId string, credentials models.CameraCredentials) error {
	if p2pId == "" {
		return errors.New("p2pId is required")
	}
	if credentials.Username == "" {
		return errors.New("username is required")
	}
	if credentials.Password == "" {
		return errors.New("password is required")
	}
	path := s.getTenantFolderpath()
	credentialJSON, err := json.Marshal(credentials)
	if err != nil {
		return errors.New("failed to convert credentials to json")
	}
	//TODO: Check what happens if this already exists
	if err = s.secretsStorage.createSecret(p2pId, string(credentialJSON), path); err != nil {
		return fmt.Errorf("failed to store credentials: %w", err)
	}
	return nil
}

func (s *TenantSecretsStorage) GetCameraCredentials(p2pId string) (models.CameraCredentials, error) {
	if p2pId == "" {
		return models.CameraCredentials{}, errors.New("p2pId is required")
	}
	path := s.getTenantFolderpath()
	jsonBlob, err := s.secretsStorage.getSecret(p2pId, path)
	if err != nil {
		return models.CameraCredentials{}, fmt.Errorf("could not get secrets from infisical: %w", err)
	}

	var credentials models.CameraCredentials
	if err := json.Unmarshal([]byte(jsonBlob), &credentials); err != nil {
		return models.CameraCredentials{}, fmt.Errorf("could not unmarshal camera credentials: %w", err)
	}

	if credentials.Username == "" {
		return models.CameraCredentials{}, errors.New("stored credentials have no username")
	}
	if credentials.Password == "" {
		return models.CameraCredentials{}, errors.New("stored credentials have no password")
	}

	return credentials, nil
}

func (s *TenantSecretsStorage) UpdateCameraCredentials(p2pId string, credentials models.CameraCredentials) error {
	if p2pId == "" {
		return errors.New("p2pId is required")
	}
	if credentials.Username == "" {
		return errors.New("username is required")
	}
	if credentials.Password == "" {
		return errors.New("password is required")
	}
	path := s.getTenantFolderpath()
	credentialJSON, err := json.Marshal(credentials)
	if err != nil {
		return fmt.Errorf("failed to convert credentials to json: %w", err)
	}
	if err = s.secretsStorage.updateSecret(p2pId, string(credentialJSON), path); err != nil {
		slog.Error("failed to update credentials", "p2pId", p2pId, "err", err)
		return errors.New("failed to update credentials")
	}
	return nil
}

func (s *TenantSecretsStorage) DeleteCameraCredentials(p2pId string) error {
	if p2pId == "" {
		return errors.New("p2pId is required")
	}
	return s.secretsStorage.deleteSecret(p2pId, s.getTenantFolderpath())
}

func (s *TenantSecretsStorage) getTenantFolderpath() string {
	return "/" + s.TenantId.String()
}
