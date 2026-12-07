package httpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRouteHandler(t *testing.T) {
	const cause = "dial tcp 10.0.0.5:5432: connection refused"
	tests := []struct {
		name       string
		handler    routeHandler
		wantStatus int
		wantBody   map[string]string
	}{
		{
			name: "success",
			handler: func(w http.ResponseWriter, r *http.Request) error {
				return WriteHTTPResponseMessage(w, "created", http.StatusCreated)
			},
			wantStatus: http.StatusCreated,
			wantBody:   map[string]string{"message": "created"},
		},
		{
			name: "http error",
			handler: func(w http.ResponseWriter, r *http.Request) error {
				return badRequest("missing name parameter", errors.New(cause))
			},
			wantStatus: http.StatusBadRequest,
			wantBody:   map[string]string{"code": "bad_request", "message": "missing name parameter"},
		},
		{
			name: "wrapped http error",
			handler: func(w http.ResponseWriter, r *http.Request) error {
				return fmt.Errorf("creating grouping: %w", notFound("grouping not found", errors.New(cause)))
			},
			wantStatus: http.StatusNotFound,
			wantBody:   map[string]string{"code": "not_found", "message": "grouping not found"},
		},
		{
			name: "plain error",
			handler: func(w http.ResponseWriter, r *http.Request) error {
				return errors.New(cause)
			},
			wantStatus: http.StatusInternalServerError,
			wantBody:   map[string]string{"code": "internal", "message": "internal server error"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tc.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
			if rec.Code != tc.wantStatus {
				t.Errorf("Expected status %d, got %d", tc.wantStatus, rec.Code)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("Expected Content-Type application/json, got %q", got)
			}
			// Comparing every field, not just the expected ones, also catches a cause leaking into an extra field.
			var got map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("Failed to decode the body %q: %v", rec.Body.String(), err)
			}
			if !maps.Equal(got, tc.wantBody) {
				t.Errorf("Expected body %v, got %s", tc.wantBody, rec.Body.String())
			}
		})
	}
}
