// Package server is the Worldloom backend (Go port of packages/server): worlds, pages, search,
// spoiler filtering, visual tools, import/export, sync, encryption and the /api/v1 HTTP API.
package server

import "fmt"

// APIError is returned to clients as {"error":{code,message,requestId,details}}.
type APIError struct {
	Status  int
	Code    string
	Message string
	Details any
}

func (e *APIError) Error() string { return e.Message }

func apiErr(status int, code, format string, a ...any) *APIError {
	return &APIError{Status: status, Code: code, Message: fmt.Sprintf(format, a...)}
}
func notFound(what string) *APIError               { return apiErr(404, "not_found", "%s not found", what) }
func badRequest(format string, a ...any) *APIError { return apiErr(400, "bad_request", format, a...) }
func conflict(format string, a ...any) *APIError   { return apiErr(409, "conflict", format, a...) }
