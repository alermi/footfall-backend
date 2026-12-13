package httpserver

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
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

func TestErrorsLoadingTheCaller(t *testing.T) {
	tenantServer := newTenantTestServer(t)
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{name: "caller isn't authenticated", err: fmt.Errorf("loading the user: %w", auth.ErrUnauthenticated), wantStatus: http.StatusUnauthorized, wantCode: "unauthorized"},
		{name: "load failed", err: errors.New("clerk is down"), wantStatus: http.StatusInternalServerError, wantCode: "internal"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tenantServer.authService.BuildUserAuthInformationFromRequestContextFunc = func(ctx context.Context) (*auth.UserAuthInformation, error) {
				return nil, tc.err
			}
			status, body := sendRequest(t, tenantServer, http.MethodGet, RouteCameras, "")
			if status != tc.wantStatus {
				t.Fatalf("Expected status %d, got %d: %s", tc.wantStatus, status, body)
			}
			if got := codeFromErrorBody(t, body); got != tc.wantCode {
				t.Errorf("Expected error code %q, got %s", tc.wantCode, body)
			}
		})
	}
}
