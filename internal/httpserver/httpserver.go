package httpserver

import (
	"github.com/alermi/footfall-backend/internal/auth"
	"github.com/alermi/footfall-backend/internal/service"
	"net/http"
)

func NewServer(
	authService auth.AuthService,
	tenantManagementService *service.TenantManagementService,
	tenantServiceFactory *service.TenantServiceFactory,
	cameraActivityServiceFactory *service.CameraActivityServiceFactory,
	allowedOrigins []string,
) http.Handler {
	corsMiddleware := createCORSMiddleware(allowedOrigins)
	headerAuthorizationMiddleware := WithHeaderAuthorization(authService)
	recoverMiddleware := createRecoverMiddleware()
	userInformationMiddleware := WithUserInformation(authService)

	mux := http.NewServeMux()

	mux.HandleFunc("GET "+ROUTE_HEALTH, healthCheckHandler)

	authenticatedMux := http.NewServeMux()
	addRoutes(authenticatedMux, tenantManagementService, tenantServiceFactory, cameraActivityServiceFactory)

	var authenticatedHandler http.Handler = authenticatedMux
	authenticatedHandler = userInformationMiddleware(authenticatedHandler)
	authenticatedHandler = headerAuthorizationMiddleware(authenticatedHandler)

	mux.Handle("/", authenticatedHandler)

	var handler http.Handler = mux
	handler = corsMiddleware(handler)
	handler = recoverMiddleware(handler)
	return handler
}
