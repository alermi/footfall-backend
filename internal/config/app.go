package config

type AppConfig struct {
	DevMode                    bool
	TenantManagementSchemaName string
}

func LoadAppConfig() AppConfig {
	devModeEnv := getEnvOptional("DEV_MODE", "false")
	devMode := devModeEnv == "true"

	tenantManagementSchemaName := getEnvOptional("TENANT_MANAGEMENT_SCHEMA_NAME", "base")

	return AppConfig{
		DevMode:                    devMode,
		TenantManagementSchemaName: tenantManagementSchemaName,
	}
}
