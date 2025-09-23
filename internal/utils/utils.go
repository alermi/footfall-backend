package utils

import (
	"fmt"
	"net/http"
)

func WriteHTTPError(w http.ResponseWriter, statusCode int, errorMessage string) {
	http.Error(w, fmt.Sprintf(`{"error": "%s"}`, errorMessage), statusCode)
}

func WriteHTTPUnauthorizedError(w http.ResponseWriter) {
	WriteHTTPError(w, http.StatusUnauthorized, "unauthorized")
}

func WriteHTTPForbiddenError(w http.ResponseWriter) {
	WriteHTTPError(w, http.StatusForbidden, "forbidden")
}
