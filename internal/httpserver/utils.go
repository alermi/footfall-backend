package httpserver

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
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

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		slog.Warn("Error reading request body", "error", err)
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			WriteHTTPError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return false
		}
		WriteHTTPError(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	if err := json.Unmarshal(body, dst); err != nil {
		slog.Warn("Error parsing request body", "error", err)
		WriteHTTPError(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}

func parseIDPathValue(w http.ResponseWriter, r *http.Request, name string) (uint, bool) {
	id, err := strconv.ParseUint(r.PathValue(name), 10, strconv.IntSize)
	if err != nil {
		slog.Warn("Invalid path parameter", "name", name, "error", err)
		WriteHTTPError(w, http.StatusBadRequest, "invalid "+name)
		return 0, false
	}
	return uint(id), true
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
