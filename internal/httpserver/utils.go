package httpserver

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
)

func decodeJSONBody(r *http.Request, dst any) error {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			return newHTTPError(http.StatusRequestEntityTooLarge, codeBodyTooLarge, "request body too large", err)
		}
		return badRequest("invalid request body", err)
	}
	if err := json.Unmarshal(body, dst); err != nil {
		return badRequest("invalid request body", err)
	}
	return nil
}

func parseIDPathValue(r *http.Request, name string) (uint, error) {
	id, err := strconv.ParseUint(r.PathValue(name), 10, strconv.IntSize)
	if err != nil {
		return 0, badRequest("invalid "+name, err)
	}
	return uint(id), nil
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

func WriteHTTPResponseMessage(w http.ResponseWriter, message string, statusCode int) error {
	bodyStruct := httpBodyWithMessage{Message: message}
	body, err := json.Marshal(bodyStruct)
	if err != nil {
		return internalServerError("internal unknown error", err)
	}
	WriteHTTPResponse(w, body, statusCode)
	return nil
}
