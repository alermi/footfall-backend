package httpserver

import (
	"context"
	"go-listen/internal/rssdkwrapper"
	"go-listen/internal/service"
	"go-listen/internal/testutils"
	"log/slog"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	err := testutils.ClearTestStorage(ctx)
	if err != nil {
		slog.Error("Error on clear test storage", "error", err)
		os.Exit(1)
	}
	err = service.InitializeTestTenantManagementSchema(ctx)
	if err != nil {
		slog.Error("Error on initialize test storage", "error", err)
		os.Exit(1)
	}
	exitCode := m.Run()

	wrapper := &rssdkwrapper.SDKWrapper{}
	if wrapper.IsInitialized() {
		_ = wrapper.Uninit()
	}

	err = testutils.ClearTestStorage(ctx)
	if err != nil {
		slog.Error("Error on clear test storage", "error", err)
	}
	os.Exit(exitCode)
}
