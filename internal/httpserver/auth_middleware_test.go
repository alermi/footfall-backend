package httpserver

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alermi/footfall-backend/internal/auth"
)

func TestRejectedSessionTokenGetsJSONUnauthorized(t *testing.T) {
	// The mock auth service accepts every token, so only the real one can reject this one.
	authService, err := auth.NewClerkService(auth.ServiceConfig{
		SystemAdminOrganizationID: "org_unused",
		ClerkSecretKey:            "sk_test_unused",
	})
	if err != nil {
		t.Fatalf("Failed to create the Clerk auth service: %v", err)
	}
	// A token that doesn't parse reaches the next handler, so this also catches a token that stopped parsing.
	handler := WithHeaderAuthorization(authService)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("Expected the request to stop at the authorization middleware, but it reached the next handler")
	}))

	// The header names no signing key ("kid"), so Clerk's middleware rejects the token without asking Clerk's API for one.
	encode := base64.RawURLEncoding.EncodeToString
	token := encode([]byte(`{"alg":"RS256"}`)) + "." + encode([]byte(`{}`)) + "." + encode([]byte("signature"))
	req := httptest.NewRequest(http.MethodGet, RouteCameras, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("Expected status %d, got %d", http.StatusUnauthorized, rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Expected Content-Type application/json, got %q", got)
	}
	if got := codeFromErrorBody(t, rec.Body.Bytes()); got != "unauthorized" {
		t.Errorf("Expected code unauthorized, got %q", got)
	}
}
