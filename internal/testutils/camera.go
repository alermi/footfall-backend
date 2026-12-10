package testutils

import (
	"testing"

	"github.com/alermi/footfall-backend/internal/config"
)

func RequireCamera(t *testing.T, number int) config.CameraFixture {
	t.Helper()
	if !hasCameraSDK {
		t.Skip("skipping test because this build has no camera SDK")
	}
	fixture, err := config.LoadCameraFixture(number)
	if err != nil {
		t.Fatalf("Failed to load camera %d config: %v", number, err)
	}
	if !fixture.IsConfigured() {
		t.Skipf("skipping test because camera %d config is missing", number)
	}
	return fixture
}
