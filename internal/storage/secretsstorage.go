package storage

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"

	"github.com/alermi/footfall-backend/internal/config"

	"github.com/google/uuid"
	infisical "github.com/infisical/go-sdk"
	"github.com/infisical/go-sdk/packages/models"
)

type SecretsStorage struct {
	infisicalClient      infisical.InfisicalClientInterface
	infisicalEnvironment string
	infisicalProjectID   string
	infisicalMutex       sync.Mutex
}

func NewSecretsStorage(ctx context.Context, cfg config.InfisicalConfig) (*SecretsStorage, error) {
	client, err := connectVault(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &SecretsStorage{
		infisicalClient:      client,
		infisicalEnvironment: cfg.Environment,
		infisicalProjectID:   cfg.ProjectID,
		infisicalMutex:       sync.Mutex{},
	}, nil
}

func connectVault(ctx context.Context, cfg config.InfisicalConfig) (infisical.InfisicalClientInterface, error) {
	client := infisical.NewInfisicalClient(ctx, infisical.Config{
		SiteUrl: cfg.URL,
	})

	_, err := client.Auth().UniversalAuthLogin(cfg.MachineClientID, cfg.MachineClientSecret)
	if err != nil {
		slog.Error("Authentication failed", "error", err)
		return nil, err
	}

	return client, nil
}

func (s *SecretsStorage) CreateTenantFolder(tenantID uuid.UUID) error {
	return s.createSecretFolder(tenantID.String(), "/")
}

func (s *SecretsStorage) DeleteTenantFolder(tenantID uuid.UUID) error {
	return s.DeleteFolderByName(tenantID.String(), "/")
}

func (s *SecretsStorage) GetAllFoldersInPath(path string) ([]models.Folder, error) {
	s.infisicalMutex.Lock()
	defer s.infisicalMutex.Unlock()

	folders, err := s.infisicalClient.Folders().List(infisical.ListFoldersOptions{
		ProjectID:   s.infisicalProjectID,
		Environment: s.infisicalEnvironment,
		Path:        path,
	})
	if err != nil {
		slog.Error("Error listing folders in path", "path", path, "error", err)
		return nil, err
	}
	return folders, nil
}

func (s *SecretsStorage) DeleteFolderByName(folderName, path string) error {
	s.infisicalMutex.Lock()
	defer s.infisicalMutex.Unlock()
	_, err := s.infisicalClient.Folders().Delete(infisical.DeleteFolderOptions{
		FolderName:  folderName,
		ProjectID:   s.infisicalProjectID,
		Environment: s.infisicalEnvironment,
		Path:        path,
	})
	if err != nil {
		slog.Error("Error deleting folder", "folderName", folderName, "path", path, "error", err)
		return err
	}
	slog.Info("Folder deleted successfully", "folderName", folderName, "path", path)
	return nil
}

// TODO: Refuse outside dev mode, as SchemaManager.DeleteSchema does. Today only ClearAllData's check guards this.
func (s *SecretsStorage) DeleteFolderByID(folderID, path string) error {
	s.infisicalMutex.Lock()
	defer s.infisicalMutex.Unlock()
	_, err := s.infisicalClient.Folders().Delete(infisical.DeleteFolderOptions{
		FolderID:    folderID,
		ProjectID:   s.infisicalProjectID,
		Environment: s.infisicalEnvironment,
		Path:        path,
	})
	if err != nil {
		slog.Error("Error deleting folder", "folderID", folderID, "error", err)
		return err
	}
	slog.Info("Folder deleted successfully", "folderID", folderID)
	return nil
}

func validateInfisicalKey(key string) error {
	if key == "" {
		return errors.New("secret key is empty")
	}
	if strings.Contains(key, "/") {
		return errors.New("secret key must not contain '/'")
	}
	return nil
}

func (s *SecretsStorage) createSecret(key, value, path string) error {
	if err := validateInfisicalKey(key); err != nil {
		return err
	}
	s.infisicalMutex.Lock()
	defer s.infisicalMutex.Unlock()
	_, err := s.infisicalClient.Secrets().Create(infisical.CreateSecretOptions{
		SecretKey:   key,
		SecretValue: value,
		Environment: s.infisicalEnvironment,
		ProjectID:   s.infisicalProjectID,
		SecretPath:  path,
	})
	return err
}
func (s *SecretsStorage) updateSecret(key, value, path string) error {
	if err := validateInfisicalKey(key); err != nil {
		return err
	}
	s.infisicalMutex.Lock()
	defer s.infisicalMutex.Unlock()
	_, err := s.infisicalClient.Secrets().Update(infisical.UpdateSecretOptions{
		SecretKey:      key,
		NewSecretValue: value,
		Environment:    s.infisicalEnvironment,
		ProjectID:      s.infisicalProjectID,
		SecretPath:     path,
	})
	return err
}

func (s *SecretsStorage) deleteSecret(key, path string) error {
	if err := validateInfisicalKey(key); err != nil {
		return err
	}
	s.infisicalMutex.Lock()
	defer s.infisicalMutex.Unlock()
	_, err := s.infisicalClient.Secrets().Delete(infisical.DeleteSecretOptions{
		SecretKey:   key,
		Environment: s.infisicalEnvironment,
		ProjectID:   s.infisicalProjectID,
		SecretPath:  path,
	})
	return err
}
func (s *SecretsStorage) createSecretFolder(name string, path string) error {
	s.infisicalMutex.Lock()
	defer s.infisicalMutex.Unlock()

	_, err := s.infisicalClient.Folders().Create(infisical.CreateFolderOptions{
		Name:        name,
		Path:        path,
		Environment: s.infisicalEnvironment,
		ProjectID:   s.infisicalProjectID,
	})
	return err
}

func (s *SecretsStorage) getSecret(key, path string) (string, error) {
	if err := validateInfisicalKey(key); err != nil {
		return "", err
	}
	s.infisicalMutex.Lock()
	defer s.infisicalMutex.Unlock()
	secret, err := s.infisicalClient.Secrets().Retrieve(infisical.RetrieveSecretOptions{
		SecretKey:   key,
		Environment: s.infisicalEnvironment,
		ProjectID:   s.infisicalProjectID,
		SecretPath:  path,
	})
	if err != nil {
		return "", err
	}
	return secret.SecretValue, nil
}
