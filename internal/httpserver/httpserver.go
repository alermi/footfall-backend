package httpserver

import (
	"github.com/alermi/footfall-backend/internal/auth"
	"github.com/alermi/footfall-backend/internal/service"
	"net/http"
)

// The limit wraps the whole mux, so a route's own MaxBytesReader can lower it but not raise it.
const maxRequestBodyBytes = 64 << 10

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

	mux.Handle("GET "+ROUTE_HEALTH, routeHandler(healthCheckHandler))

	authenticatedMux := http.NewServeMux()
	addRoutes(authenticatedMux, tenantManagementService, tenantServiceFactory, cameraActivityServiceFactory)

	var authenticatedHandler http.Handler = authenticatedMux
	authenticatedHandler = userInformationMiddleware(authenticatedHandler)
	authenticatedHandler = headerAuthorizationMiddleware(authenticatedHandler)

	mux.Handle("/", authenticatedHandler)

	var handler http.Handler = mux
	handler = http.MaxBytesHandler(handler, maxRequestBodyBytes)
	handler = corsMiddleware(handler)
	handler = recoverMiddleware(handler)
	return handler
}
