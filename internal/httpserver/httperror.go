package httpserver

import (
	"errors"
	"log/slog"
	"net/http"
)

type httpError struct {
	status  int
	message string // sent to the client
	cause   error  // logged only, never sent to the client
}

func (e *httpError) Error() string {
	if e.cause == nil {
		return e.message
	}
	return e.message + ": " + e.cause.Error()
}

func (e *httpError) Unwrap() error {
	return e.cause
}

func newHTTPError(status int, clientMessage string, cause error) error {
	return &httpError{status: status, message: clientMessage, cause: cause}
}

func badRequest(clientMessage string, cause error) error {
	return newHTTPError(http.StatusBadRequest, clientMessage, cause)
}

func notFound(clientMessage string, cause error) error {
	return newHTTPError(http.StatusNotFound, clientMessage, cause)
}

func internalServerError(clientMessage string, cause error) error {
	return newHTTPError(http.StatusInternalServerError, clientMessage, cause)
}

func unauthorized(cause error) error {
	return newHTTPError(http.StatusUnauthorized, "unauthorized", cause)
}

func forbidden(cause error) error {
	return newHTTPError(http.StatusForbidden, "forbidden", cause)
}

func WriteHTTPError(w http.ResponseWriter, r *http.Request, err error) {
	var httpErr *httpError
	if !errors.As(err, &httpErr) {
		// An error that isn't an httpError can carry internal details, so the client only gets a generic message.
		httpErr = &httpError{status: http.StatusInternalServerError, message: "internal server error", cause: err}
	}

	// 5xx means the server failed and someone should look; 4xx means the client sent a bad request, which is
	// routine traffic, so keeping it at Warn stops bad requests from flooding the Error level.
	level := slog.LevelWarn
	if httpErr.status >= http.StatusInternalServerError {
		level = slog.LevelError
	}
	slog.Log(r.Context(), level, "Request failed", "method", r.Method, "path", r.URL.Path, "status", httpErr.status, "message", httpErr.message, "error", err)
	http.Error(w, httpErr.message, httpErr.status)
}
