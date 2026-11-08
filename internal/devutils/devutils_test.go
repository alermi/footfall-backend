package devutils

import (
	"errors"
	"go-listen/internal/storage"
	"testing"
)

// The dependencies are zero values on purpose: the check has to refuse before anything touches them.
func TestClearAllDataRefusesOutsideDevMode(t *testing.T) {
	t.Setenv("DEV_MODE", "false")
	if err := ClearAllData(t.Context(), storage.StorageLayer{}); !errors.Is(err, errNotDevMode) {
		t.Errorf("Expected errNotDevMode, got: %v", err)
	}
}

func TestSeedTenantsRefusesOutsideDevMode(t *testing.T) {
	t.Setenv("DEV_MODE", "false")
	if _, err := SeedTenants(t.Context(), nil, nil); !errors.Is(err, errNotDevMode) {
		t.Errorf("Expected errNotDevMode, got: %v", err)
	}
}
