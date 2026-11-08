package config

type TenantSeed struct {
	ClerkOrgID string        // blank leaves the tenant unlinked
	Camera     CameraFixture // unconfigured leaves it without a camera
}

type SeedConfig struct {
	Tenants []TenantSeed
}

func LoadSeedConfig() (SeedConfig, error) {
	camera1, err := LoadCameraFixture(1)
	if err != nil {
		return SeedConfig{}, err
	}
	camera2, err := LoadCameraFixture(2)
	if err != nil {
		return SeedConfig{}, err
	}

	// The organizations are optional like the cameras: the dev stack must still start
	// for a developer with zero, one or two of them.
	return SeedConfig{Tenants: []TenantSeed{
		{ClerkOrgID: getEnvOptional("CLERK_ORG_1_ID", ""), Camera: camera1},
		{ClerkOrgID: getEnvOptional("CLERK_ORG_2_ID", ""), Camera: camera2},
	}}, nil
}
