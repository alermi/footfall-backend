package constants

import "time"

const (
	TenantIDHeader             = "X-Tenant-ID"
	TenantSchemaPrefix         = "tenant_"
	OrphanedTenantSchemaPrefix = "orphaned_"

	HoursInDay = 24

	FetchCCTimeout              = 30 * time.Second
	ClientConnectTimeout        = 20 * time.Second
	SDKLoginCallTimeout         = 10 * time.Second
	SDKLogoutCallTimeout        = 10 * time.Second
	SDKCreateDeviceCallTimeout  = 10 * time.Second
	SDKDestroyDeviceCallTimeout = 10 * time.Second

	HTTPClientTimeout = 10 * time.Second
)
