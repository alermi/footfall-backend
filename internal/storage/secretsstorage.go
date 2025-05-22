package storage

import (
	"context"
	"log"
	"os"
	"sync"

	infisical "github.com/infisical/go-sdk"
)

type SecretsStorage struct {
	infisicalClient      infisical.InfisicalClientInterface
	infisicalEnvironment string
	infisicalProjectId   string
	infisicalUrl         string
	infisicalClientId    string
	infisicalMutex       sync.Mutex
}

func NewSecretsStorage(infisicalUrl, machineClientId, machineClientSecret, infisicalEnvironment, infisicalProjectId string) (*SecretsStorage, error) {
	client := connectVault(infisicalUrl, machineClientId, machineClientSecret)
	return &SecretsStorage{
		infisicalClient:      client,
		infisicalEnvironment: infisicalEnvironment,
		infisicalProjectId:   infisicalProjectId,
		infisicalUrl:         infisicalUrl,
		infisicalClientId:    machineClientId,
	}, nil
}

func connectVault(siteUrl, clientId, clientSecret string) infisical.InfisicalClientInterface {
	client := infisical.NewInfisicalClient(context.Background(), infisical.Config{
		SiteUrl: siteUrl,
	})

	_, err := client.Auth().UniversalAuthLogin(clientId, clientSecret)

	if err != nil {
		log.Printf("Authentication failed: %v", err)
		os.Exit(1)
	}

	return client
}

// TODO: Get rid of this clear!
func (s *SecretsStorage) ClearCameraCredentials() error {
	//TODO: Separate the vault into tenants as well
	_, err := s.infisicalClient.Folders().Delete(infisical.DeleteFolderOptions{
		FolderName:  "cameraCredentials",
		ProjectID:   s.infisicalProjectId,
		Environment: s.infisicalEnvironment,
		Path:        "/",
	})
	return err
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

func (s *SecretsStorage) createSecretFolder(name string, path string) {
	s.infisicalMutex.Lock()
	defer s.infisicalMutex.Unlock()

	//TODO: Check what happens if this already exists
	s.infisicalClient.Folders().Create(infisical.CreateFolderOptions{
		Name:        name,
		Path:        CAMERA_CREDENTIALS_FOLDER_PATH,
		Environment: s.infisicalEnvironment,
		ProjectID:   s.infisicalProjectId,
	})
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

func (s *SecretsStorage) StoreCameraCredentials(p2pId, username, password string) error {
	s.createSecretFolder(p2pId, CAMERA_CREDENTIALS_FOLDER_PATH)

	//TODO: Check what happens if this already exists
	if err := s.createSecret("username", username, CAMERA_CREDENTIALS_FOLDER_PATH+p2pId); err != nil {
		return err
	}
	if err := s.createSecret("password", password, CAMERA_CREDENTIALS_FOLDER_PATH+p2pId); err != nil {
		return err
	}
	return nil
}

func (s *SecretsStorage) GetCameraCredentials(p2pId string) (string, string, error) {
	username, err := s.getSecret("username", CAMERA_CREDENTIALS_FOLDER_PATH+p2pId)
	if err != nil {
		return "", "", err
	}
	password, err := s.getSecret("password", CAMERA_CREDENTIALS_FOLDER_PATH+p2pId)
	if err != nil {
		return "", "", err
	}
	return username, password, nil
}
