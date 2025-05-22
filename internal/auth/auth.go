package auth

import (
	"errors"
	"log"
	"net/http"
	"os"

	clerkhttp "github.com/clerk/clerk-sdk-go/v2/http"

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
