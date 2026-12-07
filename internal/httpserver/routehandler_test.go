package httpserver

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRouteHandler(t *testing.T) {
	const cause = "dial tcp 10.0.0.5:5432: connection refused"
	tests := []struct {
		name       string
		handler    routeHandler
		wantStatus int
		wantBody   string
	}{
		{
			name: "success",
			handler: func(w http.ResponseWriter, r *http.Request) error {
				return WriteHTTPResponseMessage(w, "created", http.StatusCreated)
			},
			wantStatus: http.StatusCreated,
			wantBody:   `{"message":"created"}`,
		},
		{
			name: "http error",
			handler: func(w http.ResponseWriter, r *http.Request) error {
				return badRequest("missing name parameter", errors.New(cause))
			},
			wantStatus: http.StatusBadRequest,
			wantBody:   "missing name parameter",
		},
		{
			name: "wrapped http error",
			handler: func(w http.ResponseWriter, r *http.Request) error {
				return fmt.Errorf("creating grouping: %w", notFound("grouping not found", errors.New(cause)))
			},
			wantStatus: http.StatusNotFound,
			wantBody:   "grouping not found",
		},
		{
			name: "plain error",
			handler: func(w http.ResponseWriter, r *http.Request) error {
				return errors.New(cause)
			},
			wantStatus: http.StatusInternalServerError,
			wantBody:   "internal server error",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tc.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
			if rec.Code != tc.wantStatus {
				t.Errorf("Expected status %d, got %d", tc.wantStatus, rec.Code)
			}
			if got := strings.TrimSpace(rec.Body.String()); got != tc.wantBody {
				t.Errorf("Expected body %q, got %q", tc.wantBody, got)
			}
		})
	}
}
