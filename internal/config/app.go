package config

import (
	"strings"
)

type AppConfig struct {
	AllowedOrigins             []string
	DevMode                    bool
	TenantManagementSchemaName string
}

func LoadAppConfig() (AppConfig, error) {
	originsEnv := getEnvOptional("ALLOWED_ORIGINS", "")
	originsSlice := strings.Split(originsEnv, ",")
	allowedOrigins := make([]string, 0, len(originsSlice))
	for _, origin := range originsSlice {
		trimmedValue := strings.TrimSpace(origin)
		if trimmedValue != "" {
			allowedOrigins = append(allowedOrigins, trimmedValue)
		}
	}

	devModeEnv := getEnvOptional("DEV_MODE", "false")
	devMode := devModeEnv == "true"

	tenantManagementSchemaName := getEnvOptional("TENANT_MANAGEMENT_SCHEMA_NAME", "base")

	return AppConfig{
		AllowedOrigins:             allowedOrigins,
		DevMode:                    devMode,
		TenantManagementSchemaName: tenantManagementSchemaName,
	}, nil
}
