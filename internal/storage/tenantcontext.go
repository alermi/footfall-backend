package storage

import "github.com/google/uuid"

type TenantContext struct {
	TenantDB      *TenantDB
	TenantSecrets *TenantSecretsStorage
	TenantId      uuid.UUID
}
