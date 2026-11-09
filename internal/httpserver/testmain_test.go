package httpserver

import (
	"context"
	"github.com/alermi/footfall-backend/internal/devutils"
	"github.com/alermi/footfall-backend/internal/rssdkwrapper"
	"github.com/alermi/footfall-backend/internal/service"
	"github.com/alermi/footfall-backend/internal/storage"
	"log/slog"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

// run exists so deferred cleanup executes before os.Exit, which skips defers.
func run(m *testing.M) int {
	ctx := context.Background()
	storageLayer, err := storage.BootstrapStorageLayerFromEnv(ctx)
	if err != nil {
		slog.Error("Error on bootstrap test storage", "error", err)
		return 1
	}
	defer func() { _ = storageLayer.Close() }()

	err = devutils.ClearAllData(ctx, storageLayer)
	if err != nil {
		slog.Error("Error on clear test storage", "error", err)
		return 1
	}
	err = service.InitializeTestTenantManagementSchema(ctx)
	if err != nil {
		slog.Error("Error on initialize test storage", "error", err)
		return 1
	}
	exitCode := m.Run()

	adapter := rssdkwrapper.SDKAdapter{}
	if adapter.IsInitialized() {
		_ = adapter.Uninit()
	}

	err = devutils.ClearAllData(ctx, storageLayer)
	if err != nil {
		slog.Error("Error on clear test storage", "error", err)
	}
	return exitCode
}
