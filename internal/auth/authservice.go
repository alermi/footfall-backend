package auth

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"

	clerkhttp "github.com/clerk/clerk-sdk-go/v2/http"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/clerk/clerk-sdk-go/v2/user"
)

// AuthService defines the interface for authentication and authorization operations
type AuthService interface {
	Initialize() error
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

func NewClerkAuthService(systemAdminOrganizationID string) *ClerkAuthService {
	return &ClerkAuthService{
		systemAdminOrganizationID: systemAdminOrganizationID,
	}
}

func (c *ClerkAuthService) Initialize() error {
	clerkSecretKey, exists := os.LookupEnv("CLERK_SECRET_KEY")

	clerk.SetKey(clerkSecretKey)
	if !exists {
		log.Println("Clerk key not found in environment variables")
		return errors.New("Clerk key not found in environment variables")
	}
	return nil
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
		log.Printf("Error getting user from request: %v", err)
		return nil, err
	}
	log.Printf("Processing authentication for user ID: %s", usr.ID)
	organizationIDs, err := getUserOrganizationIDs(ctx, usr.ID)
	if err != nil {
		log.Printf("Error getting organization IDs for user %s: %v", usr.ID, err)
		return nil, err
	}
	isSysAdmin := checkIfUserIsSystemAdmin(organizationIDs, c.systemAdminOrganizationID)
	log.Printf("User %s has %d organization(s), is system admin: %v", usr.ID, len(organizationIDs), isSysAdmin)
	return &UserAuthInformation{ClerkUserID: usr.ID, IsSystemAdmin: isSysAdmin, ClerkOrganizationIDs: organizationIDs}, nil
}
func getUserOrganizationIDs(ctx context.Context, userID string) ([]string, error) {
	log.Printf("Fetching organization memberships for user: %s", userID)
	memberships, err := user.ListOrganizationMemberships(ctx, userID, &user.ListOrganizationMembershipsParams{})
	if err != nil {
		log.Printf("Error getting organization IDs for user %s: %v", userID, err)
		return nil, err
	}

	organizationIDs := make([]string, len(memberships.OrganizationMemberships))
	for i, membership := range memberships.OrganizationMemberships {
		organizationIDs[i] = membership.Organization.ID
	}
	log.Printf("Found %d organization memberships for user %s: %v", len(organizationIDs), userID, organizationIDs)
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
