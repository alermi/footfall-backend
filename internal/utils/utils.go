package utils

import "net/http"

func WriteHTTPError(w http.ResponseWriter, statusCode int, errorMessage string) {
	http.Error(w, `{"error": "`+errorMessage+`"}`, statusCode)
}

func WriteHTTPUnauthorizedError(w http.ResponseWriter) {
	WriteHTTPError(w, http.StatusUnauthorized, "unauthorized")
}

func WriteHTTPForbiddenError(w http.ResponseWriter) {
	WriteHTTPError(w, http.StatusForbidden, "forbidden")
}
