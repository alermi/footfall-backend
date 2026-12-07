package config

type InfisicalConfig struct {
	URL                 string
	MachineClientID     string
	MachineClientSecret string
	Environment         string
	ProjectID           string
}

func LoadInfisicalConfig() (InfisicalConfig, error) {
	url, err := getEnv("INFISICAL_URL")
	if err != nil {
		return InfisicalConfig{}, err
	}
	env, err := getEnv("INFISICAL_ENVIRONMENT")
	if err != nil {
		return InfisicalConfig{}, err
	}
	projectID, err := getEnv("INFISICAL_PROJECT_ID")
	if err != nil {
		return InfisicalConfig{}, err
	}

	clientID, err := getEnv("INFISICAL_MACHINE_CLIENT_ID")
	if err != nil {
		return InfisicalConfig{}, err
	}
	clientSecret, err := getEnv("INFISICAL_MACHINE_CLIENT_SECRET")
	if err != nil {
		return InfisicalConfig{}, err
	}

	return InfisicalConfig{
		URL:                 url,
		MachineClientID:     clientID,
		MachineClientSecret: clientSecret,
		Environment:         env,
		ProjectID:           projectID,
	}, nil
}
