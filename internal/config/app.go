package config

import (
	"log/slog"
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
		slog.Error("Failed to load allowed origins", "error", err)
		originsEnv = ""
	}
	originsSlice := strings.Split(originsEnv, ",")
	allowedOrigins := make([]string, 0, len(originsSlice))
	for _, origin := range originsSlice {
		trimmedValue := strings.TrimSpace(origin)
		if trimmedValue != "" {
			allowedOrigins = append(allowedOrigins, trimmedValue)
		}
	}

	devModeEnv, _ := os.LookupEnv("DEV_MODE")
	devMode := devModeEnv == "true"

	return AppConfig{
		AllowedOrigins: allowedOrigins,
		DevMode:        devMode,
	}, nil
}
