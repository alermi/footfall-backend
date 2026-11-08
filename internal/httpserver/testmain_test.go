package httpserver

import (
	"context"
	"github.com/alermi/footfall-backend/internal/rssdkwrapper"
	"github.com/alermi/footfall-backend/internal/service"
	"github.com/alermi/footfall-backend/internal/testutils"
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

	adapter := rssdkwrapper.SDKAdapter{}
	if adapter.IsInitialized() {
		_ = adapter.Uninit()
	}

	err = testutils.ClearTestStorage(ctx)
	if err != nil {
		slog.Error("Error on clear test storage", "error", err)
	}
	os.Exit(exitCode)
}
