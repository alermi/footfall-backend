package httpserver

import (
	"go-listen/internal/auth"
	"go-listen/internal/cameraactivity"
	"go-listen/internal/storage"
	"net/http"
)

func NewServer(deviceCommunicator cameraactivity.DeviceCommunicator, authService auth.AuthService, tenantManager *storage.TenantManager, allowedOrigins []string) http.Handler {
	corsMiddleware := createCORSMiddleware(allowedOrigins)
	headerAuthorizationMiddleware := WithHeaderAuthorization(authService)
	recoverMiddleware := createRecoverMiddleware()
	userInformationMiddleware := WithUserInformation(authService)

	mux := http.NewServeMux()
	addRoutes(mux, deviceCommunicator, authService, tenantManager)
	var handler http.Handler = mux

	handler = userInformationMiddleware(handler)
	handler = headerAuthorizationMiddleware(handler)
	handler = corsMiddleware(handler)
	handler = recoverMiddleware(handler)
	return handler
}
