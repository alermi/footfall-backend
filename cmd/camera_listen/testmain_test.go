package main

import (
	"os"
	"testing"

	"github.com/alermi/footfall-backend/internal/rssdkwrapper"
)

// Ensures native SDK is properly torn down after all tests, preventing
// process-abort during shutdown when running with -race.
func TestMain(m *testing.M) {
	exitCode := m.Run()

	adapter := rssdkwrapper.SDKAdapter{}
	if adapter.IsInitialized() {
		_ = adapter.Uninit()
	}

	os.Exit(exitCode)
}
