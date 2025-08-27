package httpserver

import (
	"go-listen/internal/rssdkwrapper"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	exitCode := m.Run()

	wrapper := &rssdkwrapper.SDKWrapper{}
	if wrapper.IsInitialized() {
		_ = wrapper.Uninit()
	}

	os.Exit(exitCode)
}
