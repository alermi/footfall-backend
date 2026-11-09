package testutils

import (
	"github.com/alermi/footfall-backend/internal/constants"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/google/uuid"
)

func SendRequestToServer(server *httptest.Server, method, endpoint, body string, tenantID uuid.UUID) (*http.Response, error) {
	req, err := http.NewRequest(method, server.URL+endpoint, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if tenantID != uuid.Nil {
		req.Header.Set(constants.TENANT_ID_HEADER, tenantID.String())
	}
	resp, err := server.Client().Do(req)
	if err != nil {
		return nil, err
	}
	return resp, nil
}
