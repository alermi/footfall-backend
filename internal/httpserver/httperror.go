package httpserver

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
)

// Clients switch on the code, never on the message, so renaming a code breaks them. Each constructor below gives
// the error its status's default code; an error gets its own code only when a client needs to tell it apart from
// other errors with the same status.
type errorCode string

const (
	codeBadRequest   errorCode = "bad_request"
	codeUnauthorized errorCode = "unauthorized"
	codeForbidden    errorCode = "forbidden"
	codeNotFound     errorCode = "not_found"
	codeBodyTooLarge errorCode = "body_too_large"
	codeInternal     errorCode = "internal"

	codeCameraAlreadyExists    errorCode = "camera_already_exists"
	codeCameraGroupingNotFound errorCode = "camera_grouping_not_found"
	codeCameraConnectionFailed errorCode = "camera_connection_failed"
	codeCameraFetchFailed      errorCode = "camera_fetch_failed"

	codeInitialInvitationAlreadyExists errorCode = "initial_invitation_already_exists"
	codeEmailAlreadyRegistered         errorCode = "email_already_registered"
	codeEmailAlreadyInvited            errorCode = "email_already_invited"
)

type httpError struct {
	status  int
	code    errorCode // sent to the client
	message string    // sent to the client
	cause   error     // logged only, never sent to the client
}

type httpErrorBody struct {
	Code    errorCode `json:"code"`
	Message string    `json:"message"`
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

func newHTTPError(status int, code errorCode, clientMessage string, cause error) error {
	return &httpError{status: status, code: code, message: clientMessage, cause: cause}
}

func badRequest(clientMessage string, cause error) error {
	return newHTTPError(http.StatusBadRequest, codeBadRequest, clientMessage, cause)
}

func notFound(clientMessage string, cause error) error {
	return newHTTPError(http.StatusNotFound, codeNotFound, clientMessage, cause)
}

func internalServerError(clientMessage string, cause error) error {
	return newHTTPError(http.StatusInternalServerError, codeInternal, clientMessage, cause)
}

func unauthorized(cause error) error {
	return newHTTPError(http.StatusUnauthorized, codeUnauthorized, "unauthorized", cause)
}

func forbidden(cause error) error {
	return newHTTPError(http.StatusForbidden, codeForbidden, "forbidden", cause)
}

func WriteHTTPError(w http.ResponseWriter, r *http.Request, err error) {
	var httpErr *httpError
	if !errors.As(err, &httpErr) {
		// An error that isn't an httpError can carry internal details, so the client only gets a generic message.
		httpErr = &httpError{status: http.StatusInternalServerError, code: codeInternal, message: "internal server error", cause: err}
	}

	// 5xx means the server failed and someone should look; 4xx means the client sent a bad request, which is
	// routine traffic, so keeping it at Warn stops bad requests from flooding the Error level.
	level := slog.LevelWarn
	if httpErr.status >= http.StatusInternalServerError {
		level = slog.LevelError
	}
	slog.Log(r.Context(), level, "Request failed", "method", r.Method, "path", r.URL.Path, "status", httpErr.status, "code", httpErr.code, "message", httpErr.message, "error", err)

	// json.Marshal fails only on values it can't encode, and httpErrorBody holds only strings.
	body, _ := json.Marshal(httpErrorBody{Code: httpErr.code, Message: httpErr.message})
	writeHTTPResponse(w, body, httpErr.status)
}
