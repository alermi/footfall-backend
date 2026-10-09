package config

import (
	"os"
	"testing"
)

func TestEnvHelpersTreatEmptyAsUnset(t *testing.T) {
	const key = "GO_LISTEN_TEST_ENV"

	tests := []struct {
		testName     string
		unset        bool
		value        string
		wantErr      bool
		wantRequired string
		wantOptional string
	}{
		{testName: "unset", unset: true, wantErr: true, wantOptional: "fallback"},
		{testName: "empty", value: "", wantErr: true, wantOptional: "fallback"},
		{testName: "set", value: "value", wantRequired: "value", wantOptional: "value"},
	}

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			t.Setenv(key, tc.value)
			if tc.unset {
				if err := os.Unsetenv(key); err != nil {
					t.Fatal(err)
				}
			}

			got, err := getEnv(key)
			if (err != nil) != tc.wantErr || got != tc.wantRequired {
				t.Errorf("Expected getEnv to return (%q, error: %v), got (%q, %v)", tc.wantRequired, tc.wantErr, got, err)
			}
			if got := getEnvOptional(key, "fallback"); got != tc.wantOptional {
				t.Errorf("Expected getEnvOptional to return %q, got %q", tc.wantOptional, got)
			}
		})
	}
}
