package main

import (
	"os"
	"testing"

	"go-listen/internal/rssdkwrapper"
)

// Ensures native SDK is properly torn down after all tests, preventing
// process-abort during shutdown when running with -race.
func TestMain(m *testing.M) {
	exitCode := m.Run()

	wrapper := &rssdkwrapper.SDKWrapper{}
	if wrapper.IsInitialized() {
		_ = wrapper.Uninit()
	}

	os.Exit(exitCode)
}
