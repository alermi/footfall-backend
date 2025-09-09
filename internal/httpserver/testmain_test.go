package httpserver

import (
	"context"
	"go-listen/internal/rssdkwrapper"
	"go-listen/internal/testutils"
	"log"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	err := testutils.ClearTestStorage(ctx)
	if err != nil {
		log.Fatalf("Error on clear test storage: %v", err)
	}
	err = testutils.InitializeTestStorage(ctx)
	if err != nil {
		log.Fatalf("Error on initialize test storage: %v", err)
	}
	exitCode := m.Run()

	wrapper := &rssdkwrapper.SDKWrapper{}
	if wrapper.IsInitialized() {
		_ = wrapper.Uninit()
	}

	err = testutils.ClearTestStorage(ctx)
	if err != nil {
		log.Fatalf("Error on clear test storage: %v", err)
	}
	os.Exit(exitCode)
}
