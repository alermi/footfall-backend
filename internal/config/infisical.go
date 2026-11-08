package config

type InfisicalConfig struct {
	Url                 string
	MachineClientId     string
	MachineClientSecret string
	Environment         string
	ProjectId           string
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
	projectId, err := getEnv("INFISICAL_PROJECT_ID")
	if err != nil {
		return InfisicalConfig{}, err
	}

	clientId, err := getEnv("INFISICAL_MACHINE_CLIENT_ID")
	if err != nil {
		return InfisicalConfig{}, err
	}
	clientSecret, err := getEnv("INFISICAL_MACHINE_CLIENT_SECRET")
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
