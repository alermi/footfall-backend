package auth

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"

	clerkhttp "github.com/clerk/clerk-sdk-go/v2/http"
	"github.com/clerk/clerk-sdk-go/v2/organizationmembership"

	"github.com/clerk/clerk-sdk-go/v2"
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

// TODO: Validate that this function works as expected
func CheckIfUserIsMemberOfOrganization(organizationID string, userID string) (bool, error) {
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
