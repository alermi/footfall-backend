package service

import (
	"go-listen/internal/rssdkwrapper"
	"os"
	"testing"
)

// Ensure SDK is uninitialized after all tests to avoid native abort during shutdown
func TestMain(m *testing.M) {
	exitCode := m.Run()

	if rssdkwrapper.IsInitialized() {
		_ = rssdkwrapper.Uninit()
	}

	os.Exit(exitCode)
}
