package httpserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := decodeSingleJSONValue(r.Body, dst); err != nil {
		slog.Warn("Error parsing request body", "error", err)
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			WriteHTTPError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return false
		}
		WriteHTTPError(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}

func decodeSingleJSONValue(body io.Reader, dst any) error {
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	// Reading on to EOF rejects trailing data, and counts all of it against the body size limit.
	err := decoder.Decode(&struct{}{})
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err == nil {
		return errors.New("request body has more than one JSON value")
	}
	return fmt.Errorf("reading past the JSON value: %w", err)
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
