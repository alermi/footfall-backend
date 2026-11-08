package config

// TestConfig embeds SeedConfig, and not the reverse, because tests can seed while
// regular seeding has nothing to do with tests.
type TestConfig struct {
	SeedConfig
}

func LoadTestConfig() (TestConfig, error) {
	seedConfig, err := LoadSeedConfig()
	if err != nil {
		return TestConfig{}, err
	}
	return TestConfig{SeedConfig: seedConfig}, nil
}
