package http

import "net/http"

// Request represents an HTTP request.
type Request struct {
	Method      string
	Path        string
	Query       map[string]string
	Body        interface{}
	RawBody     []byte
	ContentType string
	Headers     map[string]string
	isRetry     bool
}

// Response represents an HTTP response.
type Response struct {
	StatusCode int
	Body       []byte
	Headers    http.Header
}
