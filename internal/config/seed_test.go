package config

import "testing"

func TestClerkOrgsAreOptionalAndIndependent(t *testing.T) {
	tests := []struct {
		testName string
		org1     string
		org2     string
	}{
		{testName: "neither"},
		{testName: "only org 1", org1: "org_1"},
		{testName: "only org 2", org2: "org_2"},
		{testName: "both", org1: "org_1", org2: "org_2"},
	}

	for _, tc := range tests {
		t.Run(tc.testName, func(t *testing.T) {
			t.Setenv("CLERK_ORG_1_ID", tc.org1)
			t.Setenv("CLERK_ORG_2_ID", tc.org2)

			seedConfig, err := LoadSeedConfig()
			if err != nil {
				t.Fatalf("Expected LoadSeedConfig to succeed, got %v", err)
			}
			if len(seedConfig.Tenants) != 2 {
				t.Fatalf("Expected 2 tenants, got %d", len(seedConfig.Tenants))
			}
			if got := seedConfig.Tenants[0].ClerkOrgID; got != tc.org1 {
				t.Errorf("Expected tenant 1's organization to be %q, got %q", tc.org1, got)
			}
			if got := seedConfig.Tenants[1].ClerkOrgID; got != tc.org2 {
				t.Errorf("Expected tenant 2's organization to be %q, got %q", tc.org2, got)
			}
		})
	}
}
