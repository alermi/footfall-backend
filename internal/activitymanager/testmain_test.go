package activitymanager

import (
	"go-listen/internal/rssdkwrapper"
	"os"
	"testing"
)

// Ensure SDK is uninitialized after all tests to avoid native abort during shutdown
func TestMain(m *testing.M) {
	exitCode := m.Run()

	wrapper := &rssdkwrapper.SDKWrapper{}
	if wrapper.IsInitialized() {
		_ = wrapper.Uninit()
	}

	os.Exit(exitCode)
}
