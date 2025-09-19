package auth

import (
	"context"
	"net/http"
)

type MockAuthService struct {
	// Mock behavior controls
	InitializeFunc                          func() error
	WithHeaderAuthorizationFunc             func() func(http.Handler) http.Handler
	BuildUserAuthInformationFromRequestFunc func(ctx context.Context, r *http.Request) (*UserAuthInformation, error)
}

var _ AuthService = (*MockAuthService)(nil)

func NewMockAuthService() *MockAuthService {
	return &MockAuthService{
		InitializeFunc: func() error {
			return nil
		},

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
	}
}

func (m *MockAuthService) Initialize() error {
	return m.InitializeFunc()
}

func (m *MockAuthService) WithHeaderAuthorization() func(http.Handler) http.Handler {
	return m.WithHeaderAuthorizationFunc()
}

func (m *MockAuthService) BuildUserAuthInformationFromRequest(ctx context.Context, r *http.Request) (*UserAuthInformation, error) {
	return m.BuildUserAuthInformationFromRequestFunc(ctx, r)
}
