package config

type TestConfig struct {
	P2PId1      string
	Username1   string
	Password1   string
	Port1       int
	P2PId2      string
	Username2   string
	Password2   string
	Port2       int
	ClerkOrg1ID string
	ClerkOrg2ID string
}

func LoadTestConfig() (TestConfig, error) {
	// Both cameras are optional: a developer may have zero, one or two cameras on
	// hand, and devutils seeding must still bootstrap without them.
	p2pId1 := getEnvOptional("TEST_P2P_ID_1", "")
	username1 := getEnvOptional("TEST_USERNAME_1", "")
	password1 := getEnvOptional("TEST_PASSWORD_1", "")
	port1, err := getEnvOptionalInt("TEST_PORT_1", 0)
	if err != nil {
		return TestConfig{}, err
	}

	p2pId2 := getEnvOptional("TEST_P2P_ID_2", "")
	username2 := getEnvOptional("TEST_USERNAME_2", "")
	password2 := getEnvOptional("TEST_PASSWORD_2", "")
	port2, err := getEnvOptionalInt("TEST_PORT_2", 0)
	if err != nil {
		return TestConfig{}, err
	}

	// The Clerk organisations are not camera config: seeding cannot associate the
	// tenants without them, so they stay required.
	org1ID, err := getEnv("CLERK_ORG_1_ID")
	if err != nil {
		return TestConfig{}, err
	}
	org2ID, err := getEnv("CLERK_ORG_2_ID")
	if err != nil {
		return TestConfig{}, err
	}

	return TestConfig{
		P2PId1:      p2pId1,
		Username1:   username1,
		Password1:   password1,
		Port1:       port1,
		P2PId2:      p2pId2,
		Username2:   username2,
		Password2:   password2,
		Port2:       port2,
		ClerkOrg1ID: org1ID,
		ClerkOrg2ID: org2ID,
	}, nil
}

// HasCameraOne reports whether camera 1 is fully configured. Seeding and the
// camera tests both branch on this rather than assuming the hardware is present.
func (c TestConfig) HasCameraOne() bool {
	return c.P2PId1 != "" && c.Username1 != "" && c.Password1 != "" && c.Port1 != 0
}

// HasCameraTwo reports whether camera 2 is fully configured.
func (c TestConfig) HasCameraTwo() bool {
	return c.P2PId2 != "" && c.Username2 != "" && c.Password2 != "" && c.Port2 != 0
}
