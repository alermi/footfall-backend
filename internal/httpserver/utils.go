package httpserver

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

func WriteHTTPError(w http.ResponseWriter, statusCode int, errorMessage string) {
	http.Error(w, errorMessage, statusCode)
}

func WriteHTTPUnauthorizedError(w http.ResponseWriter) {
	WriteHTTPError(w, http.StatusUnauthorized, "unauthorized")
}

func WriteHTTPForbiddenError(w http.ResponseWriter) {
	WriteHTTPError(w, http.StatusForbidden, "forbidden")
}

func WriteHTTPResponse(w http.ResponseWriter, body []byte, statusCode int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	if _, err := w.Write(body); err != nil {
		slog.Error("Failed to write HTTP response", "error", err)
	}
}

type httpBodyWithMessage struct {
	Message string `json:"message"`
}

func WriteHTTPResponseMessage(w http.ResponseWriter, message string, statusCode int) {
	bodyStruct := httpBodyWithMessage{Message: message}
	body, err := json.Marshal(bodyStruct)
	if err != nil {
		slog.Error("Failed to write HTTP response with message", "error", err)
		WriteHTTPError(w, http.StatusInternalServerError, "internal unknown error")
		return
	}
	WriteHTTPResponse(w, body, statusCode)
}
