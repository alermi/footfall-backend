package auth

import (
	"context"
	"errors"
	"go-listen/internal/storage"
	"log"
	"net/http"
	"os"

	"github.com/clerk/clerk-sdk-go/v2"
	clerkhttp "github.com/clerk/clerk-sdk-go/v2/http"
	"github.com/clerk/clerk-sdk-go/v2/organizationmembership"
	"github.com/clerk/clerk-sdk-go/v2/user"
	"github.com/google/uuid"
)

// AuthService defines the interface for authentication and authorization operations
type AuthService interface {
	Initialize() error
	WithHeaderAuthorization() func(http.Handler) http.Handler
	WithAdminAuthorization() func(http.Handler) http.Handler
	CheckIfUserIsSystemAdmin(ctx context.Context, userID string) (bool, error)
	CheckUserAccessToTenant(ctx context.Context, storage *storage.Storage, userID string, tenantID uuid.UUID) (bool, error)
	CheckUserAccessToClerkOrganization(ctx context.Context, organizationID string, userID string) (bool, error)
	GetClerkUserFromRequest(r *http.Request) (*clerk.User, error)
}

type ClerkAuthService struct{}

func NewClerkAuthService() *ClerkAuthService {
	return &ClerkAuthService{}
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

func (c *ClerkAuthService) WithAdminAuthorization() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := clerk.SessionClaimsFromContext(r.Context())
			if !ok {
				w.WriteHeader(http.StatusUnauthorized)
				w.Write([]byte(`{"error": "unauthorized"}`))
				return
			}

			usr, err := user.Get(r.Context(), claims.Subject)
			if err != nil || usr == nil {
				w.WriteHeader(http.StatusUnauthorized)
				w.Write([]byte(`{"error": "unauthorized"}`))
				return
			}

			isSystemAdmin, err := c.CheckIfUserIsSystemAdmin(r.Context(), usr.ID)
			if err != nil {
				log.Println("Error checking if user is system admin: ", err)
				http.Error(w, `{"error": "error checking system admin status"}`, http.StatusInternalServerError)
				return
			}
			if !isSystemAdmin {
				http.Error(w, `{"error": "user not authorized for this action"}`, http.StatusForbidden)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// TODO: Validate that this function works as expected
func (c *ClerkAuthService) checkIfUserIsMemberOfOrganization(ctx context.Context, organizationID string, userID string) (bool, error) {
	params := &organizationmembership.ListParams{
		OrganizationID: organizationID,
		UserIDs:        []string{userID},
	}

	memberships, err := organizationmembership.List(ctx, params)
	if err != nil {
		return false, err
	}

	if memberships != nil && memberships.TotalCount > 0 {
		return true, nil
	}

	return false, nil
}

func (c *ClerkAuthService) CheckIfUserIsSystemAdmin(ctx context.Context, userID string) (bool, error) {
	systemAdminOrganizationID := os.Getenv("SYSTEM_ADMIN_ORG_ID")
	if systemAdminOrganizationID == "" {
		log.Panic("SYSTEM_ADMIN_ORG_ID environment variable is not set")
	}

	isMember, err := c.checkIfUserIsMemberOfOrganization(ctx, systemAdminOrganizationID, userID)
	if err != nil {
		log.Printf("Error checking if user is system admin: %v", err)
		return false, err
	}
	return isMember, nil
}

func (c *ClerkAuthService) CheckUserAccessToTenant(ctx context.Context, storage *storage.Storage, userID string, tenantID uuid.UUID) (bool, error) {
	isSysAdmin, err := c.CheckIfUserIsSystemAdmin(ctx, userID)
	if err != nil {
		log.Printf("Error checking if user is system admin: %v", err)
		return false, errors.New("User access could not be verified")
	}
	if isSysAdmin {
		return true, nil
	}
	//This has to be after the admin bypass because the clerk org might not have been created yet
	tenantOrganizationID, err := storage.GetClerkOrgIdByTenantID(tenantID)
	if err != nil {
		return false, err
	}

	isMember, err := c.checkIfUserIsMemberOfOrganization(ctx, tenantOrganizationID, userID)
	if err != nil {
		log.Printf("Error checking if user has access to tenant: %v", err)
		return false, err
	}
	return isMember, nil
}

func (c *ClerkAuthService) CheckUserAccessToClerkOrganization(ctx context.Context, organizationID string, userID string) (bool, error) {
	isSysAdmin, err := c.CheckIfUserIsSystemAdmin(ctx, userID)
	if err != nil {
		log.Printf("Error checking if user is system admin: %v", err)
		return false, errors.New("User access could not be verified")
	}
	if isSysAdmin {
		return true, nil
	}

	isMember, err := c.checkIfUserIsMemberOfOrganization(ctx, organizationID, userID)
	if err != nil {
		log.Printf("Error checking if user has access to organization: %v", err)
		return false, err
	}
	return isMember, nil
}

func (c *ClerkAuthService) GetClerkUserFromRequest(r *http.Request) (*clerk.User, error) {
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
