package storage

import (
	"errors"
	"go-listen/internal/models"
	"log"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

type Tenants struct {
	db                         *gorm.DB
	TenantManagementSchemaName string
}

func NewTenantManagementDB(dsn string, tenantManagementSchemaName string) (*Tenants, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		NamingStrategy: schema.NamingStrategy{
			TablePrefix:   tenantManagementSchemaName + ".", //TODO: Remove this
			SingularTable: true,
		},
	})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		log.Printf("Failed to get database connection. Error: %v", err)
		return nil, err
	}
	//TODO: Reconsider these values
	sqlDB.SetMaxIdleConns(10)
	//TODO: Revisit this number, now that we have a connection for each tenant/schema
	sqlDB.SetMaxOpenConns(100)
	//TODO: Figure out if the app dies after 5 minutes
	sqlDB.SetConnMaxLifetime(1 * time.Hour)

	return &Tenants{
		db:                         db,
		TenantManagementSchemaName: tenantManagementSchemaName,
	}, nil
}

func (t *Tenants) CreateTenant(name string) (*models.Tenant, error) {
	tenant := &models.Tenant{Name: name}
	if err := t.db.Create(tenant).Error; err != nil {
		log.Println("Error creating tenant:", err)
		return nil, err
	}
	return tenant, nil
}

func (t *Tenants) GetAllTenants() ([]models.Tenant, error) {
	var tenants []models.Tenant
	if err := t.db.Find(&tenants).Error; err != nil {
		log.Println("Error getting all tenant IDs:", err)
		return nil, err
	}
	return tenants, nil
}

func (t *Tenants) SetClerkOrgID(tenantID uuid.UUID, clerkOrgID string) error {
	if tenantID == uuid.Nil {
		return errors.New("tried setting Clerk Org ID with empty tenantID")
	}
	if clerkOrgID == "" {
		return errors.New("tried setting Clerk Org ID with empty Clerk Org ID")
	}
	if err := t.db.Model(&models.Tenant{}).Where("id = ?", tenantID).Update("clerk_organization_id", clerkOrgID).Error; err != nil {
		log.Println("error setting Clerk Org ID:", err)
		return err
	}
	return nil
}

// TODO: Remove this. Use GetTenantByClerkOrgID instead
// TODO: Try to make this more efficient. Maybe hold it in memory and update it when a new tenant is created
func (t *Tenants) GetTenantIDByClerkOrgID(clerkOrgID string) (string, error) {
	var tenant models.Tenant
	if err := t.db.Where("clerk_organization_id = ?", clerkOrgID).First(&tenant).Error; err != nil {
		log.Println("error getting tenant ID by Clerk Org ID:", err)
		return "", err
	}
	return tenant.ID.String(), nil
}

func (t *Tenants) GetClerkOrgIdByTenantID(tenantID uuid.UUID) (string, error) {
	if tenantID == uuid.Nil {
		return "", errors.New("tried getting Clerk Org ID with empty tenantID")
	}
	var tenant models.Tenant
	if err := t.db.Where("id = ?", tenantID).First(&tenant).Error; err != nil {
		log.Println("error getting Clerk Org ID by Tenant ID:", err)
		return "", err
	}
	if tenant.ClerkOrganizationId == nil {
		return "", errors.New("tenant does not have a Clerk Org ID")
	}
	return *tenant.ClerkOrganizationId, nil
}

func (t *Tenants) GetTenantByClerkOrgID(clerkOrgID string) (*models.Tenant, error) {
	if clerkOrgID == "" {
		return nil, errors.New("tried getting tenant with empty Clerk Org ID")
	}
	var tenant models.Tenant
	if err := t.db.Where("clerk_organization_id = ?", clerkOrgID).First(&tenant).Error; err != nil {
		log.Println("error getting tenant by Clerk Org ID:", err)
		return nil, err
	}
	return &tenant, nil
}

// TODO: Get rid of auto migrate
func (t *Tenants) MigrateTenantManagementSchema() error {
	return t.db.AutoMigrate(
		models.Tenant{},
	)
}
