package httpserver

import (
	"go-listen/internal/auth"
	"go-listen/internal/cameraactivity"
	"go-listen/internal/storage"
	"go-listen/internal/tenantmanager"
	"net/http"
)

func NewServer(storage *storage.Storage, deviceCommunicator cameraactivity.DeviceCommunicator, authService auth.AuthService, tenantManager tenantmanager.Manager) http.Handler {
	corsMiddleware := createCORSMiddleware()
	headerAuthorizationMiddleware := auth.WithHeaderAuthorization(authService)
	recoverMiddleware := createRecoverMiddleware()
	userInformationMiddleware := auth.WithUserInformation(authService)

	mux := http.NewServeMux()
	addRoutes(mux, storage, deviceCommunicator, authService, tenantManager)
	var handler http.Handler = mux

	handler = userInformationMiddleware(handler)
	handler = headerAuthorizationMiddleware(handler)
	handler = corsMiddleware(handler)
	handler = recoverMiddleware(handler)
	return handler
}
