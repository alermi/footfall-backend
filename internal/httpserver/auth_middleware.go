package httpserver

import (
	"context"
	"errors"
	"fmt"
	"github.com/alermi/footfall-backend/internal/auth"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
)

type userAuthInformationContextKey struct{}

func WithHeaderAuthorization(authService auth.AuthService) func(http.Handler) http.Handler {
	return authService.WithHeaderAuthorization()
}

func WithUserInformation(authService auth.AuthService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestUser, err := authService.BuildUserAuthInformationFromRequestContext(r.Context())
			if err != nil {
				WriteHTTPError(w, r, unauthorized(err))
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
				WriteHTTPError(w, r, err)
				return
			}
			if !userAuthInformation.IsSystemAdmin {
				WriteHTTPError(w, r, forbidden(errors.New("non-admin user tried to pass WithSystemAdminAuthorization middleware")))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// This requires the WithUserInformation middleware to have been called before
// TODO: Test that a WithTenantID route answers 403 to a caller outside the tenant's org.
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

// This requires the WithUserInformation middleware to have been called before
func CheckUserCanCreateOrgForTenant(r *http.Request, tenantID uuid.UUID) (bool, error) {
	if tenantID == uuid.Nil {
		return false, fmt.Errorf("tenant ID is nil")
	}
	userAuthInformation, err := GetUserAuthInformationFromRequestContext(r)
	if err != nil {
		slog.Error("Error getting user auth information from request context", "error", err)
		return false, errors.New("user access could not be verified")
	}

	if userAuthInformation.PublicMetadata.CanCreateOrgForTenant == nil {
		return false, nil
	}
	if *userAuthInformation.PublicMetadata.CanCreateOrgForTenant != tenantID.String() {
		return false, nil
	}
	if len(userAuthInformation.ClerkOrganizationIDs) != 0 {
		return false, nil
	}
	return true, nil
}

// The information is missing only when a route is registered without WithUserInformation, which is a
// server bug. So the error isn't an httpError, and callers that return it answer with a 500 rather
// than a 4xx that blames the client.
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
