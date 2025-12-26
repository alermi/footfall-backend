package rssdkwrapper

import (
	"os"
	"testing"
)

// Ensure SDK is uninitialized after all tests to avoid native abort during shutdown
func TestMain(m *testing.M) {
	exitCode := m.Run()

	if IsInitialized() {
		_ = Uninit()
	}

	os.Exit(exitCode)
}
