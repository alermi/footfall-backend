package config

import "strconv"

type TestConfig struct {
	P2PId1          string
	Username1       string
	Password1       string
	Port1           int
	P2PId2          string
	Username2       string
	Password2       string
	Port2           int
	ClerkOrg1ID     string
	ClerkOrg2ID     string
	InfisicalConfig InfisicalConfig
	DatabaseConfig  DatabaseConfig
}

func LoadTestConfig() (TestConfig, error) {
	// These are used in devutils seeding
	p2pId1, err := getEnv("TEST_P2P_ID_1")
	if err != nil {
		return TestConfig{}, err
	}
	username1, err := getEnv("TEST_USERNAME_1")
	if err != nil {
		return TestConfig{}, err
	}
	password1, err := getEnv("TEST_PASSWORD_1")
	if err != nil {
		return TestConfig{}, err
	}
	port1Str, err := getEnv("TEST_PORT_1")
	if err != nil {
		return TestConfig{}, err
	}
	port1, err := strconv.Atoi(port1Str)
	if err != nil {
		return TestConfig{}, err
	}

	p2pId2, err := getEnv("TEST_P2P_ID_2")
	if err != nil {
		return TestConfig{}, err
	}
	username2, err := getEnv("TEST_USERNAME_2")
	if err != nil {
		return TestConfig{}, err
	}
	password2, err := getEnv("TEST_PASSWORD_2")
	if err != nil {
		return TestConfig{}, err
	}
	port2Str, err := getEnv("TEST_PORT_2")
	if err != nil {
		return TestConfig{}, err
	}
	port2, err := strconv.Atoi(port2Str)
	if err != nil {
		return TestConfig{}, err
	}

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

// LoadTestInfisicalConfig loads Infisical config from TEST_ prefixed env vars
func LoadTestInfisicalConfig() (InfisicalConfig, error) {
	url, err := getEnv("TEST_INFISICAL_URL")
	if err != nil {
		return InfisicalConfig{}, err
	}
	clientId, err := getEnv("TEST_INFISICAL_MACHINE_CLIENT_ID")
	if err != nil {
		return InfisicalConfig{}, err
	}
	clientSecret, err := getEnv("TEST_INFISICAL_MACHINE_CLIENT_SECRET")
	if err != nil {
		return InfisicalConfig{}, err
	}
	env, err := getEnv("TEST_INFISICAL_ENVIRONMENT")
	if err != nil {
		return InfisicalConfig{}, err
	}
	projectId, err := getEnv("TEST_INFISICAL_PROJECT_ID")
	if err != nil {
		return InfisicalConfig{}, err
	}

	return InfisicalConfig{
		Url:                 url,
		MachineClientId:     clientId,
		MachineClientSecret: clientSecret,
		Environment:         env,
		ProjectId:           projectId,
	}, nil
}

func LoadTestDatabaseConfig() (DatabaseConfig, error) {
	dsn, err := getEnv("TEST_GORM_DSN")
	if err != nil {
		return DatabaseConfig{}, err
	}
	return DatabaseConfig{
		DSN: dsn,
	}, nil
}
