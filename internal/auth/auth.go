package auth

import (
	"context"
	"errors"
	"go-listen/internal/utils"
	"log"
	"net/http"
)

const (
	USER_AUTH_INFORMATION_CONTEXT_KEY = "user_auth_information"
)

func getUserAuthInformationFromRequestContext(r *http.Request) (*UserAuthInformation, error) {
	userAuthInformation, ok := r.Context().Value(USER_AUTH_INFORMATION_CONTEXT_KEY).(*UserAuthInformation)
	if !ok {
		return nil, errors.New("user auth information not found in request context")
	}
	return userAuthInformation, nil
}

func WithHeaderAuthorization(authService AuthService) func(http.Handler) http.Handler {
	return authService.WithHeaderAuthorization()
}

func WithUserInformation(authService AuthService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestUser, err := authService.BuildUserAuthInformationFromRequest(r.Context(), r)
			if err != nil {
				log.Println("Error building user auth information from request: ", err)
				utils.WriteHTTPUnauthorizedError(w)
				return
			}
			r = r.WithContext(context.WithValue(r.Context(), USER_AUTH_INFORMATION_CONTEXT_KEY, requestUser))
			next.ServeHTTP(w, r)
		})
	}
}

// This requires the WithUserInformation middleware to have been called before
func WithSystemAdminAuthorization() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userAuthInformation, err := getUserAuthInformationFromRequestContext(r)
			if err != nil {
				log.Printf("Error getting user auth information from request context: %v", err)
				utils.WriteHTTPForbiddenError(w)
				return
			}
			if !userAuthInformation.IsSystemAdmin {
				log.Printf("User %s is not a system admin. Denying access.", userAuthInformation.ClerkUserID)
				utils.WriteHTTPForbiddenError(w)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// This requires the WithUserInformation middleware to have been called before
// // TODO: Validate that this function works as expected
func CheckUserAccessToClerkOrganization(r *http.Request, clerkOrganizationID string) (bool, error) {
	userAuthInformation, err := getUserAuthInformationFromRequestContext(r)
	if err != nil {
		log.Printf("Error getting user auth information from request context: %v", err)
		return false, errors.New("user access could not be verified")
	}
	if userAuthInformation.IsSystemAdmin {
		return true, nil
	}
	if clerkOrganizationID == "" && !userAuthInformation.IsSystemAdmin {
		return false, nil
	}
	//This has to be after the admin bypass because the clerk org might not have been created yet
	for _, userOrganizationID := range userAuthInformation.ClerkOrganizationIDs {
		if userOrganizationID == clerkOrganizationID {
			return true, nil
		}
	}
	return false, nil
}
