package testutils

import (
	"go-listen/internal/config"
	"testing"
)

func SkipIfCameraOneConfigMissing(t *testing.T, testConfig config.TestConfig) {
	t.Helper()
	if !testConfig.HasCameraOne() {
		t.Skip("skipping test because camera 1 config is missing")
	}
}

func SkipIfCameraTwoConfigMissing(t *testing.T, testConfig config.TestConfig) {
	t.Helper()
	if !testConfig.HasCameraTwo() {
		t.Skip("skipping test because camera 2 config is missing")
	}
}
