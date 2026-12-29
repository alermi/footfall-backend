package auth

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/google/uuid"
)

// The SDK keeps its backend in a package-level variable, so tests that call this can't run in parallel.
func useFakeClerkAPI(t *testing.T, handlers map[string]http.HandlerFunc) {
	t.Helper()
	mux := http.NewServeMux()
	for pattern, handler := range handlers {
		mux.HandleFunc(pattern, handler)
	}
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	clerk.SetBackend(clerk.NewBackend(&clerk.BackendConfig{URL: &server.URL}))
	t.Cleanup(func() { clerk.SetBackend(nil) })
}

func clerkResponse(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

func TestBuildUserAuthInformationFromRequestContext(t *testing.T) {
	userFound := clerkResponse(http.StatusOK, `{"id": "user_1"}`)
	membershipsFound := clerkResponse(http.StatusOK, `{"data": [{"organization": {"id": "org_1"}}], "total_count": 1}`)
	serverError := clerkResponse(http.StatusInternalServerError, `{"errors": [{"code": "internal_clerk_error", "message": "Oops"}]}`)

	tests := []struct {
		name                string
		noSession           bool
		getUser             http.HandlerFunc
		listMemberships     http.HandlerFunc
		wantError           bool
		wantUnauthenticated bool
	}{
		{name: "user loaded", getUser: userFound, listMemberships: membershipsFound},
		{name: "no session", noSession: true, getUser: userFound, listMemberships: membershipsFound, wantError: true, wantUnauthenticated: true},
		{
			name:                "user doesn't exist",
			getUser:             clerkResponse(http.StatusNotFound, `{"errors": [{"code": "resource_not_found", "message": "not found"}]}`),
			listMemberships:     membershipsFound,
			wantError:           true,
			wantUnauthenticated: true,
		},
		{name: "Clerk server error", getUser: serverError, listMemberships: membershipsFound, wantError: true},
		{
			name:            "rate limited",
			getUser:         clerkResponse(http.StatusTooManyRequests, `{"errors": [{"code": "too_many_requests", "message": "Too many requests"}]}`),
			listMemberships: membershipsFound,
			wantError:       true,
		},
		{
			name:            "secret key rejected",
			getUser:         clerkResponse(http.StatusUnauthorized, `{"errors": [{"code": "clerk_key_invalid", "message": "The provided Clerk Secret Key is invalid"}]}`),
			listMemberships: membershipsFound,
			wantError:       true,
		},
		{
			name: "connection dropped",
			getUser: func(w http.ResponseWriter, r *http.Request) {
				panic(http.ErrAbortHandler)
			},
			listMemberships: membershipsFound,
			wantError:       true,
		},
		{name: "membership lookup failed", getUser: userFound, listMemberships: serverError, wantError: true},
		{
			name:            "unreadable user metadata",
			getUser:         clerkResponse(http.StatusOK, `{"id": "user_1", "public_metadata": {"canCreateOrgForTenant": 1}}`),
			listMemberships: membershipsFound,
			wantError:       true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			useFakeClerkAPI(t, map[string]http.HandlerFunc{
				"GET /users/{id}":                          tc.getUser,
				"GET /users/{id}/organization_memberships": tc.listMemberships,
			})
			ctx := t.Context()
			if !tc.noSession {
				ctx = clerk.ContextWithSessionClaims(ctx, &clerk.SessionClaims{RegisteredClaims: clerk.RegisteredClaims{Subject: "user_1"}})
			}

			info, err := (&ClerkService{}).BuildUserAuthInformationFromRequestContext(ctx)
			if tc.wantError {
				if err == nil {
					t.Fatalf("Expected an error, got %+v", info)
				}
				if got := errors.Is(err, ErrUnauthenticated); got != tc.wantUnauthenticated {
					t.Errorf("Expected errors.Is(err, ErrUnauthenticated) to be %t, got error: %v", tc.wantUnauthenticated, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Expected the user to load, got error: %v", err)
			}
			if info.ClerkUserID != "user_1" || !slices.Equal(info.ClerkOrganizationIDs, []string{"org_1"}) {
				t.Errorf("Expected user_1 in org_1, got %+v", info)
			}
		})
	}
}

func TestSendOrgCreationInviteErrors(t *testing.T) {
	const email = "first.user@example.com"
	tests := []struct {
		name             string
		createInvitation http.HandlerFunc
		wantSentinel     error // nil when the error should match neither
	}{
		{
			name:             "address has an account",
			createInvitation: clerkResponse(http.StatusUnprocessableEntity, `{"errors": [{"code": "form_identifier_exists", "message": "That email address is taken. Please try another."}]}`),
			wantSentinel:     ErrEmailAlreadyRegistered,
		},
		{
			name:             "address has a pending invitation",
			createInvitation: clerkResponse(http.StatusBadRequest, `{"errors": [{"code": "duplicate_record", "message": "duplicate invitation", "long_message": "There are already pending invitations for the following email addresses: `+email+`"}]}`),
			wantSentinel:     ErrEmailAlreadyInvited,
		},
		{
			name:             "another error with status 422",
			createInvitation: clerkResponse(http.StatusUnprocessableEntity, `{"errors": [{"code": "form_param_format_invalid", "message": "is invalid"}]}`),
		},
		{
			name:             "another error with status 400",
			createInvitation: clerkResponse(http.StatusBadRequest, `{"errors": [{"code": "invitations_not_supported", "message": "Invitations are only supported on instances that accept email addresses."}]}`),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			useFakeClerkAPI(t, map[string]http.HandlerFunc{"POST /invitations": tc.createInvitation})

			_, err := (&ClerkService{}).SendOrgCreationInvite(t.Context(), email, uuid.New())
			if err == nil {
				t.Fatal("Expected an error, got none")
			}
			for _, sentinel := range []error{ErrEmailAlreadyRegistered, ErrEmailAlreadyInvited} {
				if got, want := errors.Is(err, sentinel), sentinel == tc.wantSentinel; got != want {
					t.Errorf("Expected errors.Is(err, %q) to be %t, got error: %v", sentinel, want, err)
				}
			}
			if tc.wantSentinel != nil && strings.Contains(err.Error(), email) {
				t.Errorf("Expected the error to leave out the address, because it gets logged, got: %v", err)
			}
		})
	}
}
