package rssdkwrapper

import (
	"os"
	"testing"
)

// Ensure SDK is uninitialized after all tests to avoid native abort during shutdown
func TestMain(m *testing.M) {
	exitCode := m.Run()

	adapter := SDKAdapter{}
	if adapter.IsInitialized() {
		_ = adapter.Uninit()
	}

	os.Exit(exitCode)
}
