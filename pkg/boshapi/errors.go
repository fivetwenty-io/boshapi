package boshapi

import (
	"encoding/json"
	"errors"
	"fmt"
)

// APIError represents an error from the BOSH Director API.
type APIError struct {
	Code        int    `json:"code"        yaml:"code"`
	Description string `json:"description" yaml:"description"`
}

// Error implements the error interface.
func (e *APIError) Error() string {
	return fmt.Sprintf("%s (code: %d)", e.Description, e.Code)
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

// Common BOSH API error types.
var (
	ErrNotAuthenticated   = &APIError{Code: ErrorCodeNotAuthenticated, Description: "Not authenticated"}
	ErrNotAuthorized      = &APIError{Code: ErrorCodeNotAuthorized, Description: "Not authorized"}
	ErrDirectorNotFound   = &APIError{Code: ErrorCodeDirectorNotFound, Description: "Director not found"}
	ErrBadRequest         = &APIError{Code: ErrorCodeBadRequest, Description: "Bad request"}
	ErrServerError        = &APIError{Code: ErrorCodeServerError, Description: "Server error"}
	ErrTaskNotFound       = &APIError{Code: ErrorCodeTaskNotFound, Description: "Task not found"}
	ErrDeploymentNotFound = &APIError{Code: ErrorCodeDeploymentNotFound, Description: "Deployment not found"}
	ErrConfigTypeRequired = &APIError{Code: ErrorCodeConfigTypeRequired, Description: "Config type is required"}
	ErrConfigNameRequired = &APIError{Code: ErrorCodeConfigNameRequired, Description: "Config name is required"}
)

// Sentinel errors for common client-side conditions.
var (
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

// IsNotFound checks if the error represents a not-found condition. It matches
// both DirectorNotFound (20000), TaskNotFound (60000), and
// DeploymentNotFound (70000) error codes.
func IsNotFound(err error) bool {
	apiErr := &APIError{}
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

// IsUnauthorized checks if the error is an authentication error (code 10000).
func IsUnauthorized(err error) bool {
	apiErr := &APIError{}
	if errors.As(err, &apiErr) {
		return apiErr.Code == ErrorCodeNotAuthenticated
	}

	return false
}

// IsForbidden checks if the error is an authorization error (code 10001).
func IsForbidden(err error) bool {
	apiErr := &APIError{}
	if errors.As(err, &apiErr) {
		return apiErr.Code == ErrorCodeNotAuthorized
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
