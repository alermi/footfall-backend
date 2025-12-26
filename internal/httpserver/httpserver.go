package httpserver

import (
	"go-listen/internal/auth"
	"go-listen/internal/cameraactivity"
	"go-listen/internal/service"
	"net/http"
)

func NewServer(deviceCommunicator cameraactivity.DeviceCommunicator, authService auth.AuthService, tenantManagementService *service.TenantManagementService, tenantServiceFactory *service.TenantServiceFactory, allowedOrigins []string) http.Handler {
	corsMiddleware := createCORSMiddleware(allowedOrigins)
	headerAuthorizationMiddleware := WithHeaderAuthorization(authService)
	recoverMiddleware := createRecoverMiddleware()
	userInformationMiddleware := WithUserInformation(authService)

	mux := http.NewServeMux()
	addRoutes(mux, deviceCommunicator, authService, tenantManagementService, tenantServiceFactory)
	var handler http.Handler = mux

	handler = userInformationMiddleware(handler)
	handler = headerAuthorizationMiddleware(handler)
	handler = corsMiddleware(handler)
	handler = recoverMiddleware(handler)
	return handler
}
