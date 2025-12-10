package config

import (
	"os"
	"strings"
)

type AppConfig struct {
	AllowedOrigins []string
	DevMode        bool
}

func LoadAppConfig() (AppConfig, error) {
	originsEnv, err := getEnv("ALLOWED_ORIGINS")
	if err != nil {
		return AppConfig{}, err
	}
	allowedOrigins := strings.Split(originsEnv, ",")

	devModeEnv, _ := os.LookupEnv("DEV_MODE")
	devMode := devModeEnv == "true"

	return AppConfig{
		AllowedOrigins: allowedOrigins,
		DevMode:        devMode,
	}, nil
}
