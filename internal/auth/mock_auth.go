package auth

import (
	"context"
	"go-listen/internal/storage"
	"net/http"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/google/uuid"
)

// MockAuthService implements AuthService for testing purposes
type MockAuthService struct {
	// Mock behavior controls
	InitializeFunc                         func() error
	CheckIfUserIsSystemAdminFunc           func(ctx context.Context, userID string) (bool, error)
	CheckUserAccessToTenantFunc            func(ctx context.Context, storage *storage.Storage, userID string, tenantID uuid.UUID) (bool, error)
	CheckUserAccessToClerkOrganizationFunc func(ctx context.Context, organizationID string, userID string) (bool, error)
	GetClerkUserFromRequestFunc            func(r *http.Request) (*clerk.User, error)
}

// NewMockAuthService creates a new instance of MockAuthService with default implementations
func NewMockAuthService() *MockAuthService {
	return &MockAuthService{
		InitializeFunc: func() error {
			return nil
		},
		CheckIfUserIsSystemAdminFunc: func(ctx context.Context, userID string) (bool, error) {
			return true, nil
		},
		CheckUserAccessToTenantFunc: func(ctx context.Context, storage *storage.Storage, userID string, tenantID uuid.UUID) (bool, error) {
			return true, nil
		},
		CheckUserAccessToClerkOrganizationFunc: func(ctx context.Context, organizationID string, userID string) (bool, error) {
			return true, nil
		},
		GetClerkUserFromRequestFunc: func(r *http.Request) (*clerk.User, error) {
			return &clerk.User{ID: "mock-user-id"}, nil
		},
	}
}

func (m *MockAuthService) Initialize() error {
	return m.InitializeFunc()
}

func (m *MockAuthService) WithHeaderAuthorization() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r)
		})
	}
}

func (m *MockAuthService) WithAdminAuthorization() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r)
		})
	}
}

func (m *MockAuthService) CheckIfUserIsSystemAdmin(ctx context.Context, userID string) (bool, error) {
	return m.CheckIfUserIsSystemAdminFunc(ctx, userID)
}

func (m *MockAuthService) CheckUserAccessToTenant(ctx context.Context, storage *storage.Storage, userID string, tenantID uuid.UUID) (bool, error) {
	return m.CheckUserAccessToTenantFunc(ctx, storage, userID, tenantID)
}

func (m *MockAuthService) CheckUserAccessToClerkOrganization(ctx context.Context, organizationID string, userID string) (bool, error) {
	return m.CheckUserAccessToClerkOrganizationFunc(ctx, organizationID, userID)
}

func (m *MockAuthService) GetClerkUserFromRequest(r *http.Request) (*clerk.User, error) {
	return m.GetClerkUserFromRequestFunc(r)
}
