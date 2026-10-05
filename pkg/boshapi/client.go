package boshapi

import (
	"context"
	"time"
)

// Logger interface for logging.
type Logger interface {
	Debug(msg string, fields map[string]interface{})
	Info(msg string, fields map[string]interface{})
	Warn(msg string, fields map[string]interface{})
	Error(msg string, fields map[string]interface{})
}

// Config represents client configuration for building a boshapi.Client.
//
// # Authentication precedence
//
// The following precedence is applied by the concrete client implementation:
//  1. AccessToken: if set, it is used directly as a static Bearer token.
//  2. ClientID/ClientSecret: uses the OAuth2 client_credentials grant via UAA.
//  3. Username/Password: uses HTTP Basic Authentication.
//  4. No credentials: requests are sent without authentication.
//
// # Token URL discovery
//
// If authentication via OAuth2 is required and TokenURL is not provided,
// boshclient.New will discover the UAA endpoint from GET /info
// (user_authentication.options.url) and construct TokenURL automatically.
type Config struct {
	// Required: base URL for the BOSH Director (e.g., "https://bosh.example.com:25555").
	DirectorURL string

	// Authentication options (provide one set)
	// ClientID and ClientSecret for UAA client_credentials grant.
	ClientID     string
	ClientSecret string
	// Username and Password for HTTP Basic Authentication.
	Username string
	Password string
	// AccessToken: if set, used directly as a Bearer token.
	AccessToken string
	// CACert: PEM-encoded CA certificate or path to CA certificate file for TLS verification.
	CACert string
	// TokenURL: full OAuth2 token endpoint URL. If empty and OAuth2 auth is needed,
	// the token URL is auto-discovered from the Director's /info endpoint.
	TokenURL string

	// Optional configurations
	// HTTPTimeout: timeout for one HTTP request, and for the director to start
	// answering it. Zero means 60 seconds.
	HTTPTimeout time.Duration
	// RetryMax: maximum number of retries for a request that is safe to
	// resend. Reads retry on connection failures, timeouts, and HTTP 429,
	// 502, 503, and 504; mutations retry only when the request never left
	// the client. Zero means one attempt and no retry. There is no implicit
	// default, so set it explicitly; 3 suits most directors.
	RetryMax int
	// RetryWaitMin: minimum backoff between retries.
	RetryWaitMin time.Duration
	// RetryWaitMax: maximum backoff between retries.
	RetryWaitMax time.Duration
	// SkipTLSVerify: if true, TLS certificate verification is skipped.
	// Only use for development environments.
	SkipTLSVerify bool
	// UserAgent: overrides the default User-Agent header.
	UserAgent string
	// Logger: optional structured logger.
	Logger Logger
	// Debug: enables verbose HTTP request/response logging.
	Debug bool
	// ContextID: value for the X-Bosh-Context-Id header, used to track related operations.
	ContextID string
}

// DeploymentOperationsClient provides access to deployment CRUD and related operations.
type DeploymentOperationsClient interface {
	Deployments() DeploymentsClient
	Instances() InstancesClient
	VMs() VMsClient
	Errands() ErrandsClient
	CloudCheck() CloudCheckClient
	Snapshots() SnapshotsClient
	SSHClient() SSHClient
}

// ReleasesStemcellsClient provides access to release and stemcell operations.
type ReleasesStemcellsClient interface {
	Releases() ReleasesClient
	Stemcells() StemcellsClient
	StemcellUploads() StemcellUploadsClient
	Packages() PackagesClient
}

// ConfigurationClient provides access to configuration operations.
type ConfigurationClient interface {
	Configs() ConfigsClient
	CloudConfigs() CloudConfigsClient
	RuntimeConfigs() RuntimeConfigsClient
	CPIConfigs() CPIConfigsClient
}

// DiscoveryClient provides access to service discovery operations.
type DiscoveryClient interface {
	Links() LinksClient
	LinkProviders() LinkProvidersClient
	LinkConsumers() LinkConsumersClient
}

// OrphanedResourcesClient provides access to orphaned resource management.
type OrphanedResourcesClient interface {
	Disks() DisksClient
	OrphanedVMs() OrphanedVMsClient
	Networks() NetworksClient
}

// DynamicDiskOperationsClient provides access to dynamic disk operations.
type DynamicDiskOperationsClient interface {
	DynamicDisks() DynamicDisksClient
}

// MonitoringClient provides access to monitoring and lifecycle operations.
type MonitoringClient interface {
	Tasks() TasksClient
	Events() EventsClient
	Locks() LocksClient
	Resurrection() ResurrectionClient
	Cleanup() CleanupClient
}

// VariablesDeploymentConfigsClient provides access to variables and deployment config operations.
type VariablesDeploymentConfigsClient interface {
	Variables() VariablesClient
	DeployedVariables() DeployedVariablesClient
	DeploymentConfigs() DeploymentConfigsClient
}

// ResourceClients provides access to all resource-specific clients.
type ResourceClients interface {
	DeploymentOperationsClient
	ReleasesStemcellsClient
	ConfigurationClient
	DiscoveryClient
	OrphanedResourcesClient
	DynamicDiskOperationsClient
	MonitoringClient
	VariablesDeploymentConfigsClient
}

// InfoClient provides access to BOSH Director information endpoints.
type InfoClient interface {
	GetInfo(ctx context.Context) (*Info, error)
	GetCertificateExpiry(ctx context.Context) ([]CertificateExpiry, error)
}

// DirectorClient provides access to administrative Director operations.
type DirectorClient interface {
	InfoClient
}

// Client provides access to all BOSH Director API operations.
type Client interface {
	ResourceClients
	DirectorClient
}
