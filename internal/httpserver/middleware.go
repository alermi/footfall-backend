package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"

	"github.com/google/uuid"

	"github.com/alermi/footfall-backend/internal/constants"
	"github.com/alermi/footfall-backend/internal/service"
	"github.com/alermi/footfall-backend/internal/storage"
)

type tenantIDContextKey struct{}

func tenantIDFromRequest(r *http.Request) uuid.UUID {
	stringTenantID := r.Header.Get(constants.TenantIDHeader)
	// A route that names its tenant in the path ignores the header, so the access check can't run
	// against a different tenant than the one the URL names.
	if strings.Contains(r.Pattern, "{"+PathParamTenantID+"}") {
		stringTenantID = r.PathValue(PathParamTenantID)
	}
	if stringTenantID == "" {
		return uuid.Nil
	}
	uuidTenantID, err := uuid.Parse(stringTenantID)
	if err != nil {
		return uuid.Nil
	}
	return uuidTenantID
}

// TODO: Consider some of this to the auth package
func WithTenantID(tenantManagementService *service.TenantManagementService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tenantID := tenantIDFromRequest(r)
			if tenantID == uuid.Nil {
				WriteHTTPError(w, r, badRequest("tenant ID is invalid", nil))
				return
			}
			clerkOrgID, err := tenantManagementService.ClerkOrgIDByTenantID(r.Context(), tenantID)
			if err != nil {
				if errors.Is(err, storage.ErrTenantNotFound) {
					WriteHTTPError(w, r, notFound("Tenant does not exist", err))
					return
				}
				WriteHTTPError(w, r, internalServerError("error getting clerk org ID by tenant ID", err))
				return
			}
			userHasAccess, err := CheckUserAccessToClerkOrganization(r, clerkOrgID)
			if err != nil {
				WriteHTTPError(w, r, internalServerError("error checking user access", err))
				return
			}
			if !userHasAccess {
				WriteHTTPError(w, r, forbidden(fmt.Errorf("user does not have access to clerk organization %q", clerkOrgID)))
				return
			}

			r = r.WithContext(context.WithValue(r.Context(), tenantIDContextKey{}, tenantID))
			next.ServeHTTP(w, r)
		})
	}
}

func WithTenantIDForClerkOrgCreation(tenantManagementService *service.TenantManagementService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tenantID := tenantIDFromRequest(r)
			if tenantID == uuid.Nil {
				WriteHTTPError(w, r, badRequest("tenant ID is invalid", nil))
				return
			}
			tenantExists, err := tenantManagementService.CheckIfTenantExists(r.Context(), tenantID)
			if err != nil {
				WriteHTTPError(w, r, internalServerError("Error checking if tenant exists", err))
				return
			}
			if !tenantExists {
				WriteHTTPError(w, r, notFound("Tenant does not exist", fmt.Errorf("tenant %s", tenantID)))
				return
			}
			userCanCreateOrg, err := CheckUserCanCreateOrgForTenant(r, tenantID)
			if err != nil {
				WriteHTTPError(w, r, internalServerError("Error checking if user can create org for tenant", err))
				return
			}
			if !userCanCreateOrg {
				WriteHTTPError(w, r, forbidden(fmt.Errorf("user does not have permission to create org for tenant %s", tenantID)))
				return
			}
			r = r.WithContext(context.WithValue(r.Context(), tenantIDContextKey{}, tenantID))
			next.ServeHTTP(w, r)
		})
	}
}

// The tenant ID is missing only when a route is registered without WithTenantID or
// WithTenantIDForClerkOrgCreation, which is a server bug. So the error isn't an httpError, and handlers
// that return it answer with a 500 rather than a 4xx that blames the client.
func TenantIDFromRequestContext(r *http.Request) (uuid.UUID, error) {
	tenantID, ok := r.Context().Value(tenantIDContextKey{}).(uuid.UUID)
	if !ok || tenantID == uuid.Nil {
		return uuid.Nil, errors.New("tenant id not found in request context")
	}
	return tenantID, nil
}

func tenantServiceForRequest(r *http.Request, tenantServiceFactory *service.TenantServiceFactory) (*service.TenantService, error) {
	tenantID, err := TenantIDFromRequestContext(r)
	if err != nil {
		return nil, err
	}
	tenantService, err := tenantServiceFactory.ForTenant(tenantID)
	if err != nil {
		return nil, internalServerError("could not build tenant service", err)
	}
	return tenantService, nil
}

func createRecoverMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					slog.Error("panic recovered in HTTP handler", "panic", rec, "stack", string(debug.Stack()))
					WriteHTTPError(w, r, internalServerError("internal server error", nil))
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
func createCORSMiddleware(allowedOrigins []string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" {
				for _, allowedOrigin := range allowedOrigins {
					if origin == allowedOrigin {
						w.Header().Set("Access-Control-Allow-Origin", origin)
						break
					}
				}
			}

			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, "+constants.TenantIDHeader)

			if r.Method == "OPTIONS" {
				w.WriteHeader(http.StatusOK)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
