package auth

import (
	"context"
	"errors"
	"net/http"
)

const (
	USER_AUTH_INFORMATION_CONTEXT_KEY = "user_auth_information"
)

func GetUserAuthInformationFromRequestContext(r *http.Request) (*UserAuthInformation, error) {
	userAuthInformation, ok := r.Context().Value(USER_AUTH_INFORMATION_CONTEXT_KEY).(*UserAuthInformation)
	if !ok {
		return nil, errors.New("user auth information not found in request context")
	}
	return userAuthInformation, nil
}
func PutUserAuthInformationIntoRequestContext(r *http.Request, requestUser *UserAuthInformation) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), USER_AUTH_INFORMATION_CONTEXT_KEY, requestUser))
}
