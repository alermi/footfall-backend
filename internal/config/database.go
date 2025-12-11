package config

type DatabaseConfig struct {
	DSN string
}

func LoadDatabaseConfig() (DatabaseConfig, error) {
	dsn, err := getEnv("GORM_DSN")
	if err != nil {
		return DatabaseConfig{}, err
	}
	return DatabaseConfig{
		DSN: dsn,
	}, nil
}
