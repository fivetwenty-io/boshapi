package boshapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

// APIError is an error answer from the BOSH Director. It records the HTTP
// status, the request that drew the answer, and the director's own code and
// description, so a caller can say what failed without parsing text.
type APIError struct {
	// StatusCode is the HTTP status the director answered with.
	StatusCode int `json:"-" yaml:"-"`
	// Method is the HTTP method of the request.
	Method string `json:"-" yaml:"-"`
	// Path is the request path, without the query string.
	Path string `json:"-" yaml:"-"`
	// Code is the director's numeric error code, or 0 when the body was not
	// the director's JSON error shape.
	Code int `json:"code" yaml:"code"`
	// Description is the director's description. When the body was not the
	// director's JSON error shape, it holds the body, trimmed and cut to
	// 1 KiB.
	Description string `json:"description" yaml:"description"`
}

// Error implements the error interface.
func (e *APIError) Error() string {
	return fmt.Sprintf("BOSH director answered %s %s with HTTP %d (code %d): %s",
		e.Method, e.Path, e.StatusCode, e.Code, e.Description)
}

// Common BOSH Director error codes.
const (
	ErrorCodeNotAuthenticated   = 10000
	ErrorCodeNotAuthorized      = 10001
	ErrorCodeDirectorNotFound   = 20000
	ErrorCodeBadRequest         = 40000
	ErrorCodeServerError        = 50000
	ErrorCodeTaskNotFound       = 60000
	ErrorCodeDeploymentNotFound = 70000
	ErrorCodeConfigTypeRequired = 190011
	ErrorCodeConfigNameRequired = 190012
)

// Sentinel errors for common client-side conditions.
var (
	// ErrNotFound matches, through errors.Is, an error for a resource the
	// director has no record of and that did not come as an HTTP answer, such
	// as ConfigNotFoundError.
	ErrNotFound = errors.New("not found")

	ErrConfigRequired           = errors.New("config is required")
	ErrDirectorURLRequired      = errors.New("director URL is required")
	ErrTaskTimeout              = errors.New("task polling timed out")
	ErrTaskCancelled            = errors.New("task was cancelled")
	ErrTaskFailed               = errors.New("task failed")
	ErrStaticTokenCannotRefresh = errors.New("static token cannot be refreshed")
	ErrSkipTLSOnlyInDev         = errors.New("skipTLS is only allowed in development environments")
	ErrNoUAAEndpoint            = errors.New("no UAA endpoint found in director info")
	ErrNotImplemented           = errors.New("not implemented")

	// ErrRecreateVMsCreatedBeforeRequiresRecreate is returned when
	// DeployOptions.RecreateVMsCreatedBefore is set without Recreate.
	ErrRecreateVMsCreatedBeforeRequiresRecreate = errors.New("recreate_vms_created_before requires Recreate to be true")
	// ErrRecreateVMsCreatedBeforeRequiresRecreateState is returned when
	// UpdateStateOptions.RecreateVMsCreatedBefore is set with a state other
	// than "recreate".
	ErrRecreateVMsCreatedBeforeRequiresRecreateState = errors.New(`recreate_vms_created_before requires state "recreate"`)
	// ErrRecreateVMsCreatedBeforeJobLevelOnly is returned when
	// UpdateStateOptions.RecreateVMsCreatedBefore is used with a per-instance
	// state change; the director only accepts it on job-level state changes.
	ErrRecreateVMsCreatedBeforeJobLevelOnly = errors.New("recreate_vms_created_before is only supported for job-level state changes")
	// ErrDiskNameRequired is returned when a dynamic disk operation is
	// attempted with an empty disk name.
	ErrDiskNameRequired = errors.New("disk name is required")
	// ErrProvideRequestRequired is returned when Provide is called with a nil
	// request.
	ErrProvideRequestRequired = errors.New("provide dynamic disk request is required")
	// ErrInstanceIDRequired is returned when a dynamic disk operation that
	// targets an instance is given an empty instance ID.
	ErrInstanceIDRequired = errors.New("instance ID is required")
	// ErrDiskPoolNameRequired is returned when a dynamic disk operation is
	// given an empty disk pool name.
	ErrDiskPoolNameRequired = errors.New("disk pool name is required")
	// ErrDiskSizeInvalid is returned when a dynamic disk operation is given
	// a disk size below 1.
	ErrDiskSizeInvalid = errors.New("disk size must be at least 1")
	// ErrCreateRequestRequired is returned when Create is called with a nil
	// request.
	ErrCreateRequestRequired = errors.New("create dynamic disk request is required")
	// ErrAttachRequestRequired is returned when Attach is called with a nil
	// request.
	ErrAttachRequestRequired = errors.New("attach dynamic disk request is required")
	// ErrDeploymentNameRequired is returned when Create is called with an
	// empty deployment name.
	ErrDeploymentNameRequired = errors.New("deployment name is required")
	// ErrAZRequired is returned when Create is called with an empty
	// availability zone.
	ErrAZRequired = errors.New("availability zone is required")
	// ErrDirectorInfoRequest is returned when the Director's /info endpoint
	// used for UAA discovery responds with a non-200 status.
	ErrDirectorInfoRequest = errors.New("director info request failed")
	// ErrInvalidCACert is returned when Config.CACert is neither PEM text
	// holding at least one certificate nor the path of a readable PEM file.
	ErrInvalidCACert = errors.New("invalid CACert")
)

// ConfigNotFoundError reports that the director answered GET /configs with
// HTTP 200 and a list that holds no config with the requested ID. The
// director sent no error status, so there is no APIError.
type ConfigNotFoundError struct {
	ID string
}

// Error implements the error interface.
func (e *ConfigNotFoundError) Error() string {
	return fmt.Sprintf("the director answered GET /configs with no config of ID %q. "+
		"Check that the ID is right, that it was not deleted or replaced by a "+
		"newer version, and that the UAA client has the scope to see it", e.ID)
}

// Is reports a match with ErrNotFound.
func (e *ConfigNotFoundError) Is(target error) bool {
	return target == ErrNotFound
}

// IsNotFound reports whether the director said a resource does not exist. It
// is true only for a JSON error body whose code is DirectorNotFound (20000),
// TaskNotFound (60000), or DeploymentNotFound (70000). The director answers an
// unknown route with a plain 404, which IsRouteNotFound reports instead. It
// is also true for a ConfigNotFoundError, and for any error that matches
// ErrNotFound.
func IsNotFound(err error) bool {
	if errors.Is(err, ErrNotFound) {
		return true
	}

	var apiErr *APIError
	if errors.As(err, &apiErr) {
		switch apiErr.Code {
		case ErrorCodeDirectorNotFound,
			ErrorCodeTaskNotFound,
			ErrorCodeDeploymentNotFound:
			return true
		}
	}

	return false
}

// IsRouteNotFound reports whether the director answered 404 with a body that
// is not its JSON error shape, which is how it answers a route it does not
// serve, such as "Endpoint '/tasks/42' not found.". That is a routing error,
// not a missing resource, so IsNotFound is false for it.
func IsRouteNotFound(err error) bool {
	var apiErr *APIError

	return errors.As(err, &apiErr) &&
		apiErr.StatusCode == http.StatusNotFound &&
		apiErr.Code == 0
}

// IsUnauthorized reports an authentication error: the director's code 10000,
// or HTTP 401 when the body carries no JSON code.
func IsUnauthorized(err error) bool {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.Code == ErrorCodeNotAuthenticated ||
			(apiErr.Code == 0 && apiErr.StatusCode == http.StatusUnauthorized)
	}

	return false
}

// IsForbidden reports an authorization error: the director's code 10001, or
// HTTP 403 when the body carries no JSON code.
func IsForbidden(err error) bool {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.Code == ErrorCodeNotAuthorized ||
			(apiErr.Code == 0 && apiErr.StatusCode == http.StatusForbidden)
	}

	return false
}

// ParseAPIError parses a BOSH Director error response from JSON.
func ParseAPIError(data []byte) (*APIError, error) {
	var apiErr APIError

	err := json.Unmarshal(data, &apiErr)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal API error: %w", err)
	}

	return &apiErr, nil
}
