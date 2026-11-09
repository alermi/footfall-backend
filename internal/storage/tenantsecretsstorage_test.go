package storage

import (
	"github.com/alermi/footfall-backend/internal/config"
	"github.com/alermi/footfall-backend/internal/models"
	"testing"

	"github.com/google/uuid"
)

// newTestTenantSecrets gives the test its own tenant folder. Deleting the folder deletes the secrets in it too, so the
// cleanup also covers a test that fails halfway.
func newTestTenantSecrets(t *testing.T) TenantSecrets {
	t.Helper()
	infisicalConfig, err := config.LoadInfisicalConfig()
	if err != nil {
		t.Fatalf("Failed to load the Infisical config: %v", err)
	}
	// The SDK uses this context only to stop its token-refresh goroutine, not for requests, so the cleanup still works
	// after the test's context is canceled.
	secretsStorage, err := NewSecretsStorage(t.Context(), infisicalConfig)
	if err != nil {
		t.Fatalf("Failed to log in to Infisical: %v", err)
	}
	tenantID := uuid.New()
	if err := secretsStorage.CreateTenantFolder(tenantID); err != nil {
		t.Fatalf("Failed to create the tenant folder: %v", err)
	}
	t.Cleanup(func() {
		if err := secretsStorage.DeleteTenantFolder(tenantID); err != nil {
			t.Errorf("Failed to clean up the tenant folder: %v", err)
		}
	})
	tenantSecrets, err := NewTenantSecretsStorage(secretsStorage, tenantID)
	if err != nil {
		t.Fatalf("Failed to create the tenant secrets storage: %v", err)
	}
	return tenantSecrets
}

func assertCameraCredentials(t *testing.T, tenantSecrets TenantSecrets, p2pID string, want models.CameraCredentials) {
	t.Helper()
	got, err := tenantSecrets.GetCameraCredentials(p2pID)
	if err != nil {
		t.Fatalf("Failed to read the credentials: %v", err)
	}
	if got != want {
		t.Fatalf("Expected credentials %+v, got %+v", want, got)
	}
}

// Under make test this runs as the bootstrap's member-role identity, the role the app has in dev, so it fails if that
// role can't store, read, update or delete a camera's credentials.
func TestTenantSecretsStorageStoresUpdatesAndDeletesCameraCredentials(t *testing.T) {
	tenantSecrets := newTestTenantSecrets(t)
	const p2pID = "TESTUID0000000000001"

	stored := models.CameraCredentials{Username: "test-user", Password: "first-password"}
	if err := tenantSecrets.StoreCameraCredentials(p2pID, stored); err != nil {
		t.Fatalf("Failed to store the credentials: %v", err)
	}
	assertCameraCredentials(t, tenantSecrets, p2pID, stored)

	updated := models.CameraCredentials{Username: "test-user", Password: "second-password"}
	if err := tenantSecrets.UpdateCameraCredentials(p2pID, updated); err != nil {
		t.Fatalf("Failed to update the credentials: %v", err)
	}
	assertCameraCredentials(t, tenantSecrets, p2pID, updated)

	if err := tenantSecrets.DeleteCameraCredentials(p2pID); err != nil {
		t.Fatalf("Failed to delete the credentials: %v", err)
	}
	if _, err := tenantSecrets.GetCameraCredentials(p2pID); err == nil {
		t.Fatal("Expected reading deleted credentials to fail")
	}
}
