package config

import "fmt"

type InfisicalConfig struct {
	Url                 string
	AccessToken         string
	MachineClientId     string
	MachineClientSecret string
	Environment         string
	ProjectId           string
}

func (c InfisicalConfig) UseTokenAuth() bool {
	return c.AccessToken != ""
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

	accessToken := getEnvOptional("INFISICAL_ACCESS_TOKEN", "")
	if accessToken != "" {
		return InfisicalConfig{
			Url:         url,
			AccessToken: accessToken,
			Environment: env,
			ProjectId:   projectId,
		}, nil
	}

	clientId, err := getEnv("INFISICAL_MACHINE_CLIENT_ID")
	if err != nil {
		return InfisicalConfig{}, fmt.Errorf("either INFISICAL_ACCESS_TOKEN or INFISICAL_MACHINE_CLIENT_ID must be set: %w", err)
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
