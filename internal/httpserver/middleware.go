package httpserver

import (
	"context"
	"errors"
	"github.com/alermi/footfall-backend/internal/constants"
	"github.com/alermi/footfall-backend/internal/service"
	"log/slog"
	"runtime/debug"
	"strings"

	"github.com/google/uuid"

	"net/http"
)

type tenantIdContextKey struct{}

func getTenantIDFromRequest(r *http.Request) uuid.UUID {
	stringTenantID := r.Header.Get(constants.TENANT_ID_HEADER)
	// A route that names its tenant in the path ignores the header, so the access check can't run
	// against a different tenant than the one the URL names.
	if strings.Contains(r.Pattern, "{"+PATH_PARAM_TENANT_ID+"}") {
		stringTenantID = r.PathValue(PATH_PARAM_TENANT_ID)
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
			tenantID := getTenantIDFromRequest(r)
			if tenantID == uuid.Nil {
				slog.Warn("Tenant ID is invalid", "tenant_id", tenantID.String())
				WriteHTTPError(w, http.StatusBadRequest, "tenant ID is invalid")
				return
			}
			clerkOrgID, err := tenantManagementService.GetClerkOrgIdByTenantID(r.Context(), tenantID)
			if err != nil {
				slog.Error("Error getting clerk org ID by tenant ID", "error", err)
				WriteHTTPError(w, http.StatusInternalServerError, "error getting clerk org ID by tenant ID")
				return
			}
			//TODO: Make sure this works when clerkOrgID is empty as it will be for the system admin login before there is an actual user has been created
			userHasAccess, err := CheckUserAccessToClerkOrganization(r, clerkOrgID)
			if err != nil {
				slog.Error("Error checking user access to clerk organization", "error", err)
				WriteHTTPError(w, http.StatusInternalServerError, "error checking user access")
				return
			}
			if !userHasAccess {
				slog.Warn("User does not have access to clerk organization", "clerk_org_id", clerkOrgID)
				WriteHTTPForbiddenError(w)
				return
			}

			r = r.WithContext(context.WithValue(r.Context(), tenantIdContextKey{}, tenantID))
			next.ServeHTTP(w, r)
		})
	}
}

func WithTenantIDForClerkOrgCreation(tenantManagementService *service.TenantManagementService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tenantID := getTenantIDFromRequest(r)
			if tenantID == uuid.Nil {
				slog.Warn("Tenant ID is invalid", "tenant_id", tenantID.String())
				WriteHTTPError(w, http.StatusBadRequest, "tenant ID is invalid")
				return
			}
			tenantExists, err := tenantManagementService.CheckIfTenantExists(r.Context(), tenantID)
			if err != nil {
				slog.Error("Error checking if tenant exists", "error", err)
				WriteHTTPError(w, http.StatusInternalServerError, "Error checking if tenant exists")
				return
			}
			if !tenantExists {
				slog.Warn("Tenant does not exist", "tenant_id", tenantID.String())
				WriteHTTPError(w, http.StatusNotFound, "Tenant does not exist")
				return
			}
			userCanCreateOrg, err := CheckUserCanCreateOrgForTenant(r, tenantID)
			if err != nil {
				slog.Error("Error checking if user can create org for tenant", "error", err)
				WriteHTTPError(w, http.StatusInternalServerError, "Error checking if user can create org for tenant")
				return
			}
			if !userCanCreateOrg {
				slog.Warn("User does not have permission to create org for tenant", "tenant_id", tenantID.String())
				WriteHTTPForbiddenError(w)
				return
			}
			r = r.WithContext(context.WithValue(r.Context(), tenantIdContextKey{}, tenantID))
			next.ServeHTTP(w, r)
		})
	}
}

func GetTenantIDFromRequestContext(r *http.Request) (uuid.UUID, error) {
	tenantID, ok := r.Context().Value(tenantIdContextKey{}).(uuid.UUID)
	if !ok || tenantID == uuid.Nil {
		return uuid.Nil, errors.New("tenant id not found in request context")
	}
	return tenantID, nil
}
func createRecoverMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					slog.Error("panic recovered in HTTP handler", "panic", rec, "stack", string(debug.Stack()))
					WriteHTTPError(w, http.StatusInternalServerError, "internal server error")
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
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, "+constants.TENANT_ID_HEADER)

			if r.Method == "OPTIONS" {
				w.WriteHeader(http.StatusOK)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
