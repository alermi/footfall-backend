package auth

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"

	clerkhttp "github.com/clerk/clerk-sdk-go/v2/http"
	"github.com/clerk/clerk-sdk-go/v2/organization"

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

// TODO: In the future implement a way of removing non active organizations
func GetAllOrganizationIDs() ([]string, error) {
	orgList, err := organization.List(context.Background(), &organization.ListParams{})
	if err != nil {
		log.Println("Error on get organizations: ", err)
		return nil, err
	}
	ids := make([]string, 0, len(orgList.Organizations))
	for _, org := range orgList.Organizations {
		ids = append(ids, org.ID)
	}
	return ids, nil
}
