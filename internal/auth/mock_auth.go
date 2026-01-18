package auth

import (
	"context"
	"net/http"

	"github.com/google/uuid"
)

type MockAuthService struct {
	// Mock behavior controls
	WithHeaderAuthorizationFunc             func() func(http.Handler) http.Handler
	BuildUserAuthInformationFromRequestFunc func(ctx context.Context, r *http.Request) (*UserAuthInformation, error)
	SendOrgCreationInviteFunc               func(ctx context.Context, emailAddress string, tenantID uuid.UUID) (string, error)
	RevokeInviteFunc                        func(ctx context.Context, invitationID string) error
	AttachTenantIDToClerkOrgFunc            func(ctx context.Context, clerkOrgID string, tenantID uuid.UUID) error
	ClearTenantIDFromClerkOrgFunc           func(ctx context.Context, clerkOrgID string) error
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
		BuildUserAuthInformationFromRequestFunc: func(ctx context.Context, r *http.Request) (*UserAuthInformation, error) {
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
	}
}

func (m *MockAuthService) WithHeaderAuthorization() func(http.Handler) http.Handler {
	return m.WithHeaderAuthorizationFunc()
}

func (m *MockAuthService) BuildUserAuthInformationFromRequest(ctx context.Context, r *http.Request) (*UserAuthInformation, error) {
	return m.BuildUserAuthInformationFromRequestFunc(ctx, r)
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
