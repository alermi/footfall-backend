package auth

import (
	"context"
	"net/http"

	"github.com/google/uuid"
)

type MockAuthService struct {
	// Mock behavior controls
	WithHeaderAuthorizationFunc                    func() func(http.Handler) http.Handler
	BuildUserAuthInformationFromRequestContextFunc func(ctx context.Context) (*UserAuthInformation, error)
	SendOrgCreationInviteFunc                      func(ctx context.Context, emailAddress string, tenantID uuid.UUID) (string, error)
	RevokeInviteFunc                               func(ctx context.Context, invitationID string) error
	AttachTenantIDToClerkOrgFunc                   func(ctx context.Context, clerkOrgID string, tenantID uuid.UUID) error
	ClearTenantIDFromClerkOrgFunc                  func(ctx context.Context, clerkOrgID string) error
	CreateClerkOrganizationFunc                    func(ctx context.Context, creatorID string, tenantID uuid.UUID, orgName string) (string, error)
	DeleteClerkOrganizationFunc                    func(ctx context.Context, clerkOrgID string) error
	ClearUserCreateOrgPermissionFunc               func(ctx context.Context) error
}

var _ AuthService = (*MockAuthService)(nil)

func NewMockAuthService() *MockAuthService {
	return &MockAuthService{
		WithHeaderAuthorizationFunc: func() func(http.Handler) http.Handler {
			return func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					next.ServeHTTP(w, r)
				})
			}
		},
		BuildUserAuthInformationFromRequestContextFunc: func(ctx context.Context) (*UserAuthInformation, error) {
			return &UserAuthInformation{
				ClerkUserID:          "",
				ClerkOrganizationIDs: []string{},
				IsSystemAdmin:        false,
			}, nil
		},
		SendOrgCreationInviteFunc: func(ctx context.Context, emailAddress string, tenantID uuid.UUID) (string, error) {
			return "mock_invite_id", nil
		},
		RevokeInviteFunc: func(ctx context.Context, invitationID string) error {
			return nil
		},
		AttachTenantIDToClerkOrgFunc: func(ctx context.Context, clerkOrgID string, tenantID uuid.UUID) error {
			return nil
		},
		ClearTenantIDFromClerkOrgFunc: func(ctx context.Context, clerkOrgID string) error {
			return nil
		},
		CreateClerkOrganizationFunc: func(ctx context.Context, creatorID string, tenantID uuid.UUID, orgName string) (string, error) {
			return "mock_clerk_org_id", nil
		},
		DeleteClerkOrganizationFunc: func(ctx context.Context, clerkOrgID string) error {
			return nil
		},
		ClearUserCreateOrgPermissionFunc: func(ctx context.Context) error {
			return nil
		},
	}
}

func (m *MockAuthService) WithHeaderAuthorization() func(http.Handler) http.Handler {
	return m.WithHeaderAuthorizationFunc()
}

func (m *MockAuthService) BuildUserAuthInformationFromRequestContext(ctx context.Context) (*UserAuthInformation, error) {
	return m.BuildUserAuthInformationFromRequestContextFunc(ctx)
}

func (m *MockAuthService) SendOrgCreationInvite(ctx context.Context, emailAddress string, tenantID uuid.UUID) (string, error) {
	return m.SendOrgCreationInviteFunc(ctx, emailAddress, tenantID)
}

func (m *MockAuthService) RevokeInvite(ctx context.Context, invitationID string) error {
	return m.RevokeInviteFunc(ctx, invitationID)
}

func (m *MockAuthService) AttachTenantIDToClerkOrg(ctx context.Context, clerkOrgID string, tenantID uuid.UUID) error {
	return m.AttachTenantIDToClerkOrgFunc(ctx, clerkOrgID, tenantID)
}

func (m *MockAuthService) ClearTenantIDFromClerkOrg(ctx context.Context, clerkOrgID string) error {
	return m.ClearTenantIDFromClerkOrgFunc(ctx, clerkOrgID)
}

func (m *MockAuthService) CreateClerkOrganization(ctx context.Context, creatorID string, tenantID uuid.UUID, orgName string) (string, error) {
	return m.CreateClerkOrganizationFunc(ctx, creatorID, tenantID, orgName)
}

func (m *MockAuthService) DeleteClerkOrganization(ctx context.Context, clerkOrgID string) error {
	return m.DeleteClerkOrganizationFunc(ctx, clerkOrgID)
}

func (m *MockAuthService) ClearUserCreateOrgPermission(ctx context.Context) error {
	return m.ClearUserCreateOrgPermissionFunc(ctx)
}
