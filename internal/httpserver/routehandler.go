package httpserver

import (
	"net/http"
)

// A routeHandler must not write to w before returning a non-nil error, because ServeHTTP writes the error response.
type routeHandler func(w http.ResponseWriter, r *http.Request) error

func (fn routeHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := fn(w, r); err != nil {
		WriteHTTPError(w, r, err)
	}
}
