package httpserver

import (
	"go-listen/internal/auth"
	"go-listen/internal/cameraactivity"
	"go-listen/internal/storage"
	"net/http"
	"os"
	"strings"
)

func NewServer(storage *storage.Storage, deviceCommunicator cameraactivity.DeviceCommunicator, authService auth.AuthService) http.Handler {
	corsMiddleware := createCORSMiddleware()
	headerAuthorizationMiddleware := authService.WithHeaderAuthorization()

	mux := http.NewServeMux()
	addRoutes(mux, storage, deviceCommunicator, authService)
	var handler http.Handler = mux

	handler = corsMiddleware(handler)
	handler = headerAuthorizationMiddleware(handler)
	return handler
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
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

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
