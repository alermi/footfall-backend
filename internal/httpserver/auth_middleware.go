package httpserver

import (
	"context"
	"errors"
	"go-listen/internal/auth"
	"log/slog"
	"net/http"
)

type userAuthInformationContextKey struct{}

func WithHeaderAuthorization(authService auth.AuthService) func(http.Handler) http.Handler {
	return authService.WithHeaderAuthorization()
}

func WithUserInformation(authService auth.AuthService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestUser, err := authService.BuildUserAuthInformationFromRequest(r.Context(), r)
			if err != nil {
				slog.Error("Error building user auth information from request", "error", err)
				WriteHTTPUnauthorizedError(w)
				return
			}
			r = PutUserAuthInformationIntoRequestContext(r, requestUser)
			next.ServeHTTP(w, r)
		})
	}
}

// This requires the WithUserInformation middleware to have been called before
func WithSystemAdminAuthorization() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userAuthInformation, err := GetUserAuthInformationFromRequestContext(r)
			if err != nil {
				slog.Error("Error getting user auth information from request context", "error", err)
				WriteHTTPForbiddenError(w)
				return
			}
			if !userAuthInformation.IsSystemAdmin {
				slog.Warn("User is not a system admin. Denying access.", "user_id", userAuthInformation.ClerkUserID)
				WriteHTTPForbiddenError(w)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// This requires the WithUserInformation middleware to have been called before
// // TODO: Validate that this function works as expected
func CheckUserAccessToClerkOrganization(r *http.Request, clerkOrganizationID string) (bool, error) {
	userAuthInformation, err := GetUserAuthInformationFromRequestContext(r)
	if err != nil {
		slog.Error("Error getting user auth information from request context", "error", err)
		return false, errors.New("user access could not be verified")
	}
	if userAuthInformation.IsSystemAdmin {
		return true, nil
	}
	if clerkOrganizationID == "" {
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

func GetUserAuthInformationFromRequestContext(r *http.Request) (*auth.UserAuthInformation, error) {
	userAuthInformation, ok := r.Context().Value(userAuthInformationContextKey{}).(*auth.UserAuthInformation)
	if !ok {
		return nil, errors.New("user auth information not found in request context")
	}
	return userAuthInformation, nil
}
func PutUserAuthInformationIntoRequestContext(r *http.Request, requestUser *auth.UserAuthInformation) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), userAuthInformationContextKey{}, requestUser))
}
