package constants

import "time"

const (
	TENANT_ID_HEADER              = "X-Tenant-ID"
	TENANT_SCHEMA_PREFIX          = "tenant_"
	ORPHANED_TENANT_SCHEMA_PREFIX = "orphaned_"

	HOURS_IN_DAY = 24

	FETCH_CC_TIMEOUT                = 30 * time.Second
	CLIENT_CONNECT_TIMEOUT          = 20 * time.Second
	SDK_LOGIN_CALL_TIMEOUT          = 10 * time.Second
	SDK_LOGOUT_CALL_TIMEOUT         = 10 * time.Second
	SDK_CREATE_DEVICE_CALL_TIMEOUT  = 10 * time.Second
	SDK_DESTROY_DEVICE_CALL_TIMEOUT = 10 * time.Second

	HTTP_CLIENT_TIMEOUT = 10 * time.Second
)
