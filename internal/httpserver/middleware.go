package httpserver

import (
	"context"
	"go-listen/internal/auth"
	"go-listen/internal/constants"
	"go-listen/internal/storage"
	"go-listen/internal/utils"
	"log"
	"os"
	"runtime/debug"
	"strings"

	"github.com/google/uuid"

	"net/http"
)

const (
	USER_INFORMATION_CONTEXT_KEY = "user_information"
	TENANT_ID_CONTEXT_KEY        = "tenant_id"
)

func getTenantIDFromHeader(r *http.Request) uuid.UUID {
	stringTenantID := r.Header.Get(constants.TENANT_ID_HEADER)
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
func WithTenantID(authService auth.AuthService, tenantManagementDB *storage.Tenants) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tenantID := getTenantIDFromHeader(r)
			if tenantID == uuid.Nil {
				log.Println("Tenant ID is invalid: ", tenantID.String())
				utils.WriteHTTPError(w, http.StatusBadRequest, "tenant ID is invalid")
				return
			}
			clerkOrgID, err := tenantManagementDB.GetClerkOrgIdByTenantID(tenantID)
			if err != nil {
				log.Println("Error getting clerk org ID by tenant ID: ", err)
				utils.WriteHTTPError(w, http.StatusInternalServerError, "error getting clerk org ID by tenant ID")
				return
			}
			//TODO: Make sure this works when clerkOrgID is empty as it will be for the system admin login before there is an actual user has been created
			userHasAccess, err := auth.CheckUserAccessToClerkOrganization(r, clerkOrgID)
			if err != nil {
				log.Println("Error checking user access to clerk organization: ", err)
				utils.WriteHTTPError(w, http.StatusInternalServerError, "error checking user access")
				return
			}
			if !userHasAccess {
				log.Println("User does not have access to clerk organization: ", clerkOrgID)
				utils.WriteHTTPForbiddenError(w)
				return
			}

			r = r.WithContext(context.WithValue(r.Context(), TENANT_ID_CONTEXT_KEY, tenantID))
			next.ServeHTTP(w, r)
		})
	}
}

func GetTenantIDFromRequestContext(r *http.Request) uuid.UUID {
	tenantID, ok := r.Context().Value(TENANT_ID_CONTEXT_KEY).(uuid.UUID)
	if !ok {
		return uuid.Nil
	}
	return tenantID
}
func createRecoverMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					log.Printf("panic recovered in HTTP handler: %v", rec)
					log.Println(string(debug.Stack()))
					utils.WriteHTTPError(w, http.StatusInternalServerError, "internal server error")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
func createCORSMiddleware() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			allowedOrigins := getAllowedOrigins()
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

func getAllowedOrigins() []string {
	allowedOriginsEnv := os.Getenv("ALLOWED_ORIGINS")
	if allowedOriginsEnv == "" {
		return []string{}
	}

	return strings.Split(allowedOriginsEnv, ",")
}
