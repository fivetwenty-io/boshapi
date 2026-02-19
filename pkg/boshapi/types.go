package boshapi

import "time"

// Default timeouts.
const (
	// DefaultHTTPTimeout is the default timeout for HTTP requests.
	DefaultHTTPTimeout = 30 * time.Second
)

// DeploymentRef represents a reference to a release or stemcell used by a deployment.
type DeploymentRef struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}
