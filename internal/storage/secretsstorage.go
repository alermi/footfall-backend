package storage

import (
	"context"
	"go-listen/internal/tenantmanager"
	"log"
	"sync"

	"github.com/google/uuid"
	infisical "github.com/infisical/go-sdk"
	"github.com/infisical/go-sdk/packages/models"
)

const CAMERA_CREDENTIALS_FOLDER_PATH = "/cameraCredentials/"

type SecretsStorage struct {
	infisicalClient      infisical.InfisicalClientInterface
	infisicalEnvironment string
	infisicalProjectId   string
	infisicalMutex       sync.Mutex
}

var _ tenantmanager.TenantManagerSecretsStorage = (*SecretsStorage)(nil)

func NewSecretsStorage(ctx context.Context, infisicalUrl, machineClientId, machineClientSecret, infisicalEnvironment, infisicalProjectId string) (*SecretsStorage, error) {
	client, err := connectVault(ctx, infisicalUrl, machineClientId, machineClientSecret)
	if err != nil {
		return nil, err
	}
	return &SecretsStorage{
		infisicalClient:      client,
		infisicalEnvironment: infisicalEnvironment,
		infisicalProjectId:   infisicalProjectId,
		infisicalMutex:       sync.Mutex{},
	}, nil
}

func connectVault(ctx context.Context, siteUrl, clientId, clientSecret string) (infisical.InfisicalClientInterface, error) {
	client := infisical.NewInfisicalClient(ctx, infisical.Config{
		SiteUrl: siteUrl,
	})

	_, err := client.Auth().UniversalAuthLogin(clientId, clientSecret)

	if err != nil {
		log.Printf("Authentication failed: %v", err)
		return nil, err
	}

	return client, nil
}

func (s *SecretsStorage) CreateTenantFolder(tenantId uuid.UUID) error {
	return s.createSecretFolder(tenantId.String(), "/")
}

// TODO: Get rid of this clear!
func (s *SecretsStorage) ClearTenant(tenantId uuid.UUID) error {
	_, err := s.infisicalClient.Folders().Delete(infisical.DeleteFolderOptions{
		FolderName:  tenantId.String(),
		ProjectID:   s.infisicalProjectId,
		Environment: s.infisicalEnvironment,
		Path:        "/",
	})
	return err
}

func (s *SecretsStorage) GetAllFoldersInPath(path string) ([]models.Folder, error) {
	s.infisicalMutex.Lock()
	defer s.infisicalMutex.Unlock()

	folders, err := s.infisicalClient.Folders().List(infisical.ListFoldersOptions{
		ProjectID:   s.infisicalProjectId,
		Environment: s.infisicalEnvironment,
		Path:        path,
	})
	if err != nil {
		log.Printf("Error listing folders in path %s: %v", path, err)
		return nil, err
	}
	return folders, nil
}

func (s *SecretsStorage) DeleteFolder(folderId, path string) error {
	s.infisicalMutex.Lock()
	defer s.infisicalMutex.Unlock()
	_, err := s.infisicalClient.Folders().Delete(infisical.DeleteFolderOptions{
		FolderID:    folderId,
		ProjectID:   s.infisicalProjectId,
		Environment: s.infisicalEnvironment,
		Path:        path,
	})
	if err != nil {
		log.Printf("Error deleting folder %s: %v", folderId, err)
		return err
	}
	log.Printf("Folder %s deleted successfully", folderId)
	return nil
}

//TODO: Find out if we need to close the client

func (s *SecretsStorage) createSecret(key, value, path string) error {
	s.infisicalMutex.Lock()
	defer s.infisicalMutex.Unlock()
	_, err := s.infisicalClient.Secrets().Create(infisical.CreateSecretOptions{
		SecretKey:   key,
		SecretValue: value,
		Environment: s.infisicalEnvironment,
		ProjectID:   s.infisicalProjectId,
		SecretPath:  path,
	})
	return err
}

func (s *SecretsStorage) createSecretFolder(name string, path string) error {
	s.infisicalMutex.Lock()
	defer s.infisicalMutex.Unlock()

	//TODO: Check what happens if this already exists
	_, err := s.infisicalClient.Folders().Create(infisical.CreateFolderOptions{
		Name:        name,
		Path:        path,
		Environment: s.infisicalEnvironment,
		ProjectID:   s.infisicalProjectId,
	})
	return err
}

func (s *SecretsStorage) getSecret(key, path string) (string, error) {
	s.infisicalMutex.Lock()
	defer s.infisicalMutex.Unlock()
	secret, err := s.infisicalClient.Secrets().Retrieve(infisical.RetrieveSecretOptions{
		SecretKey:   key,
		Environment: s.infisicalEnvironment,
		ProjectID:   s.infisicalProjectId,
		SecretPath:  path,
	})
	if err != nil {
		return "", err
	}
	return secret.SecretValue, nil
}
