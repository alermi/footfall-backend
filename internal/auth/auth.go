package auth

import (
	"context"
	"errors"
	"go-listen/internal/storage"
	"log"
	"net/http"
	"os"

	clerkhttp "github.com/clerk/clerk-sdk-go/v2/http"
	"github.com/clerk/clerk-sdk-go/v2/organizationmembership"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/clerk/clerk-sdk-go/v2/user"
)

func Initialize() error {
	clerkSecretKey, exists := os.LookupEnv("CLERK_SECRET_KEY")

	clerk.SetKey(clerkSecretKey)
	if !exists {
		log.Println("Clerk key not found in environment variables")
		return errors.New("Clerk key not found in environment variables")
	}
	return nil
}

func WithHeaderAuthorization() func(http.Handler) http.Handler {
	return clerkhttp.WithHeaderAuthorization()
}

// WithAdminAuthorization creates a middleware that checks if the current user is a system admin
// and returns a 403 Forbidden status if they are not
func WithAdminAuthorization() func(http.Handler) http.Handler {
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

			isSystemAdmin, err := CheckIfUserIsSystemAdmin(usr.ID)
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
func checkIfUserIsMemberOfOrganization(organizationID string, userID string) (bool, error) {
	params := &organizationmembership.ListParams{
		OrganizationID: organizationID,
		UserIDs:        []string{userID},
	}

	memberships, err := organizationmembership.List(context.Background(), params)
	if err != nil {
		return false, err
	}

	if memberships != nil && memberships.TotalCount > 0 {
		return true, nil
	}

	return false, nil

}

func CheckIfUserIsSystemAdmin(userID string) (bool, error) {
	systemAdminOrganizationID := os.Getenv("SYSTEM_ADMIN_ORG_ID")
	if systemAdminOrganizationID == "" {
		log.Panic("SYSTEM_ADMIN_ORG_ID environment variable is not set")
	}

	isMember, err := checkIfUserIsMemberOfOrganization(systemAdminOrganizationID, userID)
	if err != nil {
		log.Printf("Error checking if user is system admin: %v", err)
		return false, err
	}
	return isMember, nil
}

func CheckUserAccessToTenant(storage *storage.Storage, userID string, tenantID string) (bool, error) {
	isSysAdmin, err := CheckIfUserIsSystemAdmin(userID)
	if err != nil {
		log.Printf("Error checking if user is system admin: %v", err)
		return false, errors.New("User access could not be verified")
	}
	if isSysAdmin {
		return true, nil
	}
	//This has to be after the admin bypass because the clerk org might not have been created yet
	tenantOrganizationID, err := storage.GetClerkOrgIdByTenantID(tenantID)

	isMember, err := checkIfUserIsMemberOfOrganization(tenantOrganizationID, userID)
	if err != nil {
		log.Printf("Error checking if user has access to tenant: %v", err)
		return false, err
	}
	return isMember, nil
}

func CheckUserAccessToClerkOrganization(organizationID string, userID string) (bool, error) {
	isSysAdmin, err := CheckIfUserIsSystemAdmin(userID)
	if err != nil {
		log.Printf("Error checking if user is system admin: %v", err)
		return false, errors.New("User access could not be verified")
	}
	if isSysAdmin {
		return true, nil
	}

	isMember, err := checkIfUserIsMemberOfOrganization(organizationID, userID)
	if err != nil {
		log.Printf("Error checking if user has access to organization: %v", err)
		return false, err
	}
	return isMember, nil
}
