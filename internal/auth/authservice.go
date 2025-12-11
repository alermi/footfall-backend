package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	clerkhttp "github.com/clerk/clerk-sdk-go/v2/http"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/clerk/clerk-sdk-go/v2/user"
)

// AuthService defines the interface for authentication and authorization operations
type AuthService interface {
	WithHeaderAuthorization() func(http.Handler) http.Handler
	BuildUserAuthInformationFromRequest(ctx context.Context, r *http.Request) (*UserAuthInformation, error)
}
type UserAuthInformation struct {
	ClerkUserID          string
	IsSystemAdmin        bool
	ClerkOrganizationIDs []string
}
type ClerkAuthService struct {
	systemAdminOrganizationID string
}

var _ AuthService = (*ClerkAuthService)(nil)

type AuthServiceConfig struct {
	SystemAdminOrganizationID string
	ClerkSecretKey            string
}

func NewClerkAuthService(config AuthServiceConfig) (*ClerkAuthService, error) {
	if config.ClerkSecretKey == "" || config.SystemAdminOrganizationID == "" {
		return nil, errors.New("incomplete auth config")
	}
	clerk.SetKey(config.ClerkSecretKey)

	clerkAuthService := &ClerkAuthService{
		systemAdminOrganizationID: config.SystemAdminOrganizationID,
	}

	return clerkAuthService, nil

}

func (c *ClerkAuthService) WithHeaderAuthorization() func(http.Handler) http.Handler {
	return clerkhttp.WithHeaderAuthorization()
}

func getClerkUserFromRequest(r *http.Request) (*clerk.User, error) {
	claims, ok := clerk.SessionClaimsFromContext(r.Context())
	if !ok {
		return nil, errors.New("unauthorized")
	}

	usr, err := user.Get(r.Context(), claims.Subject)
	if err != nil || usr == nil {
		return nil, errors.New("unauthorized")
	}
	return usr, nil
}
func (c *ClerkAuthService) BuildUserAuthInformationFromRequest(ctx context.Context, r *http.Request) (*UserAuthInformation, error) {
	usr, err := getClerkUserFromRequest(r)
	if err != nil {
		slog.Error("Error getting user from request", "error", err)
		return nil, err
	}
	slog.Debug("Processing authentication for user ID", "user_id", usr.ID)
	organizationIDs, err := getUserOrganizationIDs(ctx, usr.ID)
	if err != nil {
		slog.Error("Error getting organization IDs for user", "user_id", usr.ID, "error", err)
		return nil, err
	}
	isSysAdmin := checkIfUserIsSystemAdmin(organizationIDs, c.systemAdminOrganizationID)
	return &UserAuthInformation{ClerkUserID: usr.ID, IsSystemAdmin: isSysAdmin, ClerkOrganizationIDs: organizationIDs}, nil
}
func getUserOrganizationIDs(ctx context.Context, userID string) ([]string, error) {
	slog.Debug("Fetching organization memberships for user", "user_id", userID)
	memberships, err := user.ListOrganizationMemberships(ctx, userID, &user.ListOrganizationMembershipsParams{})
	if err != nil {
		slog.Error("Error getting organization IDs for user", "user_id", userID, "error", err)
		return nil, err
	}

	organizationIDs := make([]string, len(memberships.OrganizationMemberships))
	for i, membership := range memberships.OrganizationMemberships {
		organizationIDs[i] = membership.Organization.ID
	}
	slog.Debug("Found organization memberships for user", "count", len(organizationIDs), "user_id", userID, "org_ids", organizationIDs)
	return organizationIDs, nil
}

func checkIfUserIsSystemAdmin(userOrganizationIDs []string, systemAdminOrganizationID string) bool {
	return checkIfUserIsMemberOfOrganization(userOrganizationIDs, systemAdminOrganizationID)
}

func checkIfUserIsMemberOfOrganization(userOrganizationIDs []string, organizationID string) bool {
	for _, userOrganizationID := range userOrganizationIDs {
		if userOrganizationID == organizationID {
			return true
		}
	}
	return false
}
