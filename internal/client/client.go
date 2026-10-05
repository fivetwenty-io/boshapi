package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	nethttp "net/http"
	"time"

	"github.com/fivetwenty-io/boshapi/internal/auth"
	"github.com/fivetwenty-io/boshapi/internal/constants"
	"github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
)

// Client implements the boshapi.Client interface.
// Static errors for err113 compliance.
var (
	ErrDirectorURLRequired      = errors.New("director URL is required")
	ErrNoTokenManagerConfigured = errors.New("no token manager configured")
	ErrStaticTokenCannotRefresh = errors.New("static token cannot be refreshed")
)

// Compile-time interface compliance check.
var _ boshapi.Client = (*Client)(nil)

// Client implements boshapi.Client by composing resource-specific sub-clients.
type Client struct {
	httpClient   *http.Client
	tokenManager auth.TokenManager
	baseURL      string
	logger       boshapi.Logger

	// Resource clients
	deployments       boshapi.DeploymentsClient
	instances         boshapi.InstancesClient
	vms               boshapi.VMsClient
	releases          boshapi.ReleasesClient
	stemcells         boshapi.StemcellsClient
	stemcellUploads   boshapi.StemcellUploadsClient
	tasks             boshapi.TasksClient
	events            boshapi.EventsClient
	configs           boshapi.ConfigsClient
	cloudConfigs      boshapi.CloudConfigsClient
	runtimeConfigs    boshapi.RuntimeConfigsClient
	cpiConfigs        boshapi.CPIConfigsClient
	errands           boshapi.ErrandsClient
	cloudCheck        boshapi.CloudCheckClient
	disks             boshapi.DisksClient
	dynamicDisks      boshapi.DynamicDisksClient
	snapshots         boshapi.SnapshotsClient
	links             boshapi.LinksClient
	linkProviders     boshapi.LinkProvidersClient
	linkConsumers     boshapi.LinkConsumersClient
	locks             boshapi.LocksClient
	networks          boshapi.NetworksClient
	orphanedVMs       boshapi.OrphanedVMsClient
	resurrection      boshapi.ResurrectionClient
	cleanup           boshapi.CleanupClient
	packages          boshapi.PackagesClient
	sshClient         boshapi.SSHClient
	variables         boshapi.VariablesClient
	deployedVariables boshapi.DeployedVariablesClient
	deploymentConfigs boshapi.DeploymentConfigsClient
}

// createTokenManager creates the appropriate token manager based on config.
//
// Precedence:
//  1. AccessToken + ClientID/Secret -> fallback (static first, then OAuth2)
//  2. AccessToken only -> static token
//  3. ClientID/Secret -> OAuth2 client_credentials via UAA
//  4. Username/Password -> nil (basic auth is handled by the HTTP client)
//  5. No credentials -> nil (unauthenticated)
func createTokenManager(config *boshapi.Config, httpClient *nethttp.Client) auth.TokenManager {
	if config.AccessToken != "" && config.ClientID != "" && config.ClientSecret != "" {
		return createFallbackTokenManager(config, httpClient)
	}

	if config.AccessToken != "" {
		return &staticTokenManager{token: config.AccessToken}
	}

	if config.ClientID != "" && config.ClientSecret != "" {
		return createOAuth2TokenManager(config, httpClient)
	}

	// Username/Password uses HTTP Basic Auth directly on the HTTP client,
	// not an OAuth2 password grant. Return nil so the HTTP client falls
	// through to its BasicAuth path.
	return nil
}

// createFallbackTokenManager creates a token manager that tries the static
// access token first, then falls back to OAuth2 client_credentials.
func createFallbackTokenManager(config *boshapi.Config, httpClient *nethttp.Client) auth.TokenManager {
	tokenURL := getTokenURL(config)

	oauthConfig := &auth.OAuth2Config{
		TokenURL:     tokenURL,
		ClientID:     config.ClientID,
		ClientSecret: config.ClientSecret,
		Scopes:       []string{"bosh.admin"},
		HTTPClient:   httpClient,
	}

	oauthManager := auth.NewOAuth2TokenManager(oauthConfig)

	return &fallbackTokenManager{
		staticToken:  config.AccessToken,
		oauthManager: oauthManager,
	}
}

// createOAuth2TokenManager creates an OAuth2 client_credentials token manager for UAA.
func createOAuth2TokenManager(config *boshapi.Config, httpClient *nethttp.Client) auth.TokenManager {
	tokenURL := getTokenURL(config)

	oauthConfig := &auth.OAuth2Config{
		TokenURL:     tokenURL,
		ClientID:     config.ClientID,
		ClientSecret: config.ClientSecret,
		Scopes:       []string{"bosh.admin"},
		HTTPClient:   httpClient,
	}

	return auth.NewOAuth2TokenManager(oauthConfig)
}

// getTokenURL returns the token URL from config or constructs one from the
// Director URL as a fallback. Ideally the caller discovers the UAA endpoint
// from GET /info, but this provides a reasonable default.
func getTokenURL(config *boshapi.Config) string {
	if config.TokenURL != "" {
		return config.TokenURL
	}

	// Fallback: assume UAA is co-located. The real UAA URL should be
	// discovered from /info.user_authentication.options.url in production.
	return config.DirectorURL + "/oauth/token"
}

// createHTTPClientOptions builds HTTP client options from config.
func createHTTPClientOptions(config *boshapi.Config, clients *http.Clients) []http.Option {
	httpOpts := []http.Option{http.WithClients(clients)}

	if config.Logger != nil {
		httpOpts = append(httpOpts, http.WithLogger(&loggerAdapter{logger: config.Logger}))
	}

	if config.Debug {
		httpOpts = append(httpOpts, http.WithDebug(true))
	}

	if config.UserAgent != "" {
		httpOpts = append(httpOpts, http.WithUserAgent(config.UserAgent))
	}

	if config.ContextID != "" {
		httpOpts = append(httpOpts, http.WithContextID(config.ContextID))
	}

	// Username/Password uses HTTP Basic Auth on the transport layer.
	if config.Username != "" && config.Password != "" {
		httpOpts = append(httpOpts, http.WithBasicAuth(config.Username, config.Password))
	}

	// RetryMax 0 means a single attempt. There is no implicit retry count.
	retryWaitMin := constants.DefaultRetryWaitMin
	retryWaitMax := constants.ExtendedRetryWaitMax

	if config.RetryWaitMin > 0 {
		retryWaitMin = config.RetryWaitMin
	}

	if config.RetryWaitMax > 0 {
		retryWaitMax = config.RetryWaitMax
	}

	httpOpts = append(httpOpts, http.WithRetryConfig(config.RetryMax, retryWaitMin, retryWaitMax))

	return httpOpts
}

// New creates a new BOSH Director API client.
func New(ctx context.Context, config *boshapi.Config) (*Client, error) {
	if config.DirectorURL == "" {
		return nil, ErrDirectorURLRequired
	}

	clients, err := http.NewClients(config)
	if err != nil {
		return nil, fmt.Errorf("building HTTP transport for director %s: %w", config.DirectorURL, err)
	}

	return NewWithClients(config, clients)
}

// NewWithClients creates a BOSH Director API client that sends every request,
// including its token requests, through the given HTTP clients. Callers that
// make requests before constructing the client, such as UAA discovery, pass
// the same clients so that all requests share one transport.
func NewWithClients(config *boshapi.Config, clients *http.Clients) (*Client, error) {
	if config.DirectorURL == "" {
		return nil, ErrDirectorURLRequired
	}

	// Create token manager based on available credentials.
	tokenManager := createTokenManager(config, clients.JSON)

	// Create HTTP client options.
	httpOpts := createHTTPClientOptions(config, clients)

	// Create HTTP client.
	httpClient := http.NewClient(config.DirectorURL, tokenManager, httpOpts...)

	client := &Client{
		httpClient:   httpClient,
		tokenManager: tokenManager,
		baseURL:      config.DirectorURL,
		logger:       config.Logger,
	}

	// Initialize resource clients.
	client.initializeResourceClients()

	return client, nil
}

// NewWithTokenManager creates a new BOSH Director API client with a custom token manager.
func NewWithTokenManager(config *boshapi.Config, tokenManager auth.TokenManager) (*Client, error) {
	if config.DirectorURL == "" {
		return nil, ErrDirectorURLRequired
	}

	clients, err := http.NewClients(config)
	if err != nil {
		return nil, fmt.Errorf("building HTTP transport for director %s: %w", config.DirectorURL, err)
	}

	// Create HTTP client options.
	httpOpts := createHTTPClientOptions(config, clients)

	// Create HTTP client with the provided token manager.
	httpClient := http.NewClient(config.DirectorURL, tokenManager, httpOpts...)

	client := &Client{
		httpClient:   httpClient,
		tokenManager: tokenManager,
		baseURL:      config.DirectorURL,
		logger:       config.Logger,
	}

	// Initialize resource clients.
	client.initializeResourceClients()

	return client, nil
}

// GetTokenManager returns the token manager for this client.
func (c *Client) GetTokenManager() auth.TokenManager {
	return c.tokenManager
}

// GetToken returns the current access token from the token manager.
func (c *Client) GetToken(ctx context.Context) (string, error) {
	if c.tokenManager == nil {
		return "", ErrNoTokenManagerConfigured
	}

	token, err := c.tokenManager.GetToken(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to get token: %w", err)
	}

	return token, nil
}

// GetInfo implements boshapi.Client.GetInfo.
func (c *Client) GetInfo(ctx context.Context) (*boshapi.Info, error) {
	resp, err := c.httpClient.Get(ctx, "/info", nil)
	if err != nil {
		return nil, fmt.Errorf("getting info: %w", err)
	}

	var info boshapi.Info

	err = json.Unmarshal(resp.Body, &info)
	if err != nil {
		return nil, fmt.Errorf("parsing info response: %w", err)
	}

	return &info, nil
}

// GetCertificateExpiry implements boshapi.Client.GetCertificateExpiry.
func (c *Client) GetCertificateExpiry(ctx context.Context) ([]boshapi.CertificateExpiry, error) {
	resp, err := c.httpClient.Get(ctx, "/director/certificate_expiry", nil)
	if err != nil {
		return nil, fmt.Errorf("getting certificate expiry: %w", err)
	}

	var expiry []boshapi.CertificateExpiry

	err = json.Unmarshal(resp.Body, &expiry)
	if err != nil {
		return nil, fmt.Errorf("parsing certificate expiry response: %w", err)
	}

	return expiry, nil
}

// Resource client accessors

// Deployments implements boshapi.Client.Deployments.
func (c *Client) Deployments() boshapi.DeploymentsClient {
	return c.deployments
}

// Instances implements boshapi.Client.Instances.
func (c *Client) Instances() boshapi.InstancesClient {
	return c.instances
}

// VMs implements boshapi.Client.VMs.
func (c *Client) VMs() boshapi.VMsClient {
	return c.vms
}

// Releases implements boshapi.Client.Releases.
func (c *Client) Releases() boshapi.ReleasesClient {
	return c.releases
}

// Stemcells implements boshapi.Client.Stemcells.
func (c *Client) Stemcells() boshapi.StemcellsClient {
	return c.stemcells
}

// StemcellUploads implements boshapi.Client.StemcellUploads.
func (c *Client) StemcellUploads() boshapi.StemcellUploadsClient {
	return c.stemcellUploads
}

// Tasks implements boshapi.Client.Tasks.
func (c *Client) Tasks() boshapi.TasksClient {
	return c.tasks
}

// Events implements boshapi.Client.Events.
func (c *Client) Events() boshapi.EventsClient {
	return c.events
}

// Configs implements boshapi.Client.Configs.
func (c *Client) Configs() boshapi.ConfigsClient {
	return c.configs
}

// CloudConfigs implements boshapi.Client.CloudConfigs.
func (c *Client) CloudConfigs() boshapi.CloudConfigsClient {
	return c.cloudConfigs
}

// RuntimeConfigs implements boshapi.Client.RuntimeConfigs.
func (c *Client) RuntimeConfigs() boshapi.RuntimeConfigsClient {
	return c.runtimeConfigs
}

// CPIConfigs implements boshapi.Client.CPIConfigs.
func (c *Client) CPIConfigs() boshapi.CPIConfigsClient {
	return c.cpiConfigs
}

// Errands implements boshapi.Client.Errands.
func (c *Client) Errands() boshapi.ErrandsClient {
	return c.errands
}

// CloudCheck implements boshapi.Client.CloudCheck.
func (c *Client) CloudCheck() boshapi.CloudCheckClient {
	return c.cloudCheck
}

// Disks implements boshapi.Client.Disks.
func (c *Client) Disks() boshapi.DisksClient {
	return c.disks
}

// DynamicDisks implements boshapi.Client.DynamicDisks.
func (c *Client) DynamicDisks() boshapi.DynamicDisksClient {
	return c.dynamicDisks
}

// Snapshots implements boshapi.Client.Snapshots.
func (c *Client) Snapshots() boshapi.SnapshotsClient {
	return c.snapshots
}

// Links implements boshapi.Client.Links.
func (c *Client) Links() boshapi.LinksClient {
	return c.links
}

// LinkProviders implements boshapi.Client.LinkProviders.
func (c *Client) LinkProviders() boshapi.LinkProvidersClient {
	return c.linkProviders
}

// LinkConsumers implements boshapi.Client.LinkConsumers.
func (c *Client) LinkConsumers() boshapi.LinkConsumersClient {
	return c.linkConsumers
}

// Locks implements boshapi.Client.Locks.
func (c *Client) Locks() boshapi.LocksClient {
	return c.locks
}

// Networks implements boshapi.Client.Networks.
func (c *Client) Networks() boshapi.NetworksClient {
	return c.networks
}

// OrphanedVMs implements boshapi.Client.OrphanedVMs.
func (c *Client) OrphanedVMs() boshapi.OrphanedVMsClient {
	return c.orphanedVMs
}

// Resurrection implements boshapi.Client.Resurrection.
func (c *Client) Resurrection() boshapi.ResurrectionClient {
	return c.resurrection
}

// Cleanup implements boshapi.Client.Cleanup.
func (c *Client) Cleanup() boshapi.CleanupClient {
	return c.cleanup
}

// Packages implements boshapi.Client.Packages.
func (c *Client) Packages() boshapi.PackagesClient {
	return c.packages
}

// SSHClient implements boshapi.Client.SSHClient.
func (c *Client) SSHClient() boshapi.SSHClient {
	return c.sshClient
}

// Variables implements boshapi.Client.Variables.
func (c *Client) Variables() boshapi.VariablesClient {
	return c.variables
}

// DeployedVariables implements boshapi.Client.DeployedVariables.
func (c *Client) DeployedVariables() boshapi.DeployedVariablesClient {
	return c.deployedVariables
}

// DeploymentConfigs implements boshapi.Client.DeploymentConfigs.
func (c *Client) DeploymentConfigs() boshapi.DeploymentConfigsClient {
	return c.deploymentConfigs
}

// initializeResourceClients initializes all resource-specific clients.
func (c *Client) initializeResourceClients() {
	c.deployments = NewDeploymentsClient(c.httpClient)
	c.instances = NewInstancesClient(c.httpClient)
	c.vms = NewVMsClient(c.httpClient)
	c.releases = NewReleasesClient(c.httpClient)
	c.stemcells = NewStemcellsClient(c.httpClient)
	c.stemcellUploads = NewStemcellUploadsClient(c.httpClient)
	c.tasks = NewTasksClient(c.httpClient)
	c.events = NewEventsClient(c.httpClient)
	c.configs = NewConfigsClient(c.httpClient)
	c.cloudConfigs = NewCloudConfigsClient(c.httpClient)
	c.runtimeConfigs = NewRuntimeConfigsClient(c.httpClient)
	c.cpiConfigs = NewCPIConfigsClient(c.httpClient)
	c.errands = NewErrandsClient(c.httpClient)
	c.cloudCheck = NewCloudCheckClient(c.httpClient)
	c.disks = NewDisksClient(c.httpClient)
	c.dynamicDisks = NewDynamicDisksClient(c.httpClient)
	c.snapshots = NewSnapshotsClient(c.httpClient)
	c.links = NewLinksClient(c.httpClient)
	c.linkProviders = NewLinkProvidersClient(c.httpClient)
	c.linkConsumers = NewLinkConsumersClient(c.httpClient)
	c.locks = NewLocksClient(c.httpClient)
	c.networks = NewNetworksClient(c.httpClient)
	c.orphanedVMs = NewOrphanedVMsClient(c.httpClient)
	c.resurrection = NewResurrectionClient(c.httpClient)
	c.cleanup = NewCleanupClient(c.httpClient)
	c.packages = NewPackagesClient(c.httpClient)
	c.sshClient = NewSSHClient(c.httpClient)
	c.variables = NewVariablesClient(c.httpClient)
	c.deployedVariables = NewDeployedVariablesClient(c.httpClient)
	c.deploymentConfigs = NewDeploymentConfigsClient(c.httpClient)
}

// staticTokenManager provides a static token that cannot be refreshed.
type staticTokenManager struct {
	token string
}

func (m *staticTokenManager) GetToken(ctx context.Context) (string, error) {
	return m.token, nil
}

func (m *staticTokenManager) RefreshToken(ctx context.Context) error {
	return ErrStaticTokenCannotRefresh
}

func (m *staticTokenManager) SetToken(token string, expiresAt time.Time) {
	m.token = token
}

// loggerAdapter adapts boshapi.Logger to http.Logger.
type loggerAdapter struct {
	logger boshapi.Logger
}

func (l *loggerAdapter) Debug(msg string, fields map[string]interface{}) {
	l.logger.Debug(msg, fields)
}

func (l *loggerAdapter) Info(msg string, fields map[string]interface{}) {
	l.logger.Info(msg, fields)
}

func (l *loggerAdapter) Warn(msg string, fields map[string]interface{}) {
	l.logger.Warn(msg, fields)
}

func (l *loggerAdapter) Error(msg string, fields map[string]interface{}) {
	l.logger.Error(msg, fields)
}

// fallbackTokenManager tries a static token first, then falls back to OAuth2.
type fallbackTokenManager struct {
	staticToken      string
	oauthManager     auth.TokenManager
	usingOAuth       bool
	staticTokenTried bool
}

func (m *fallbackTokenManager) GetToken(ctx context.Context) (string, error) {
	// If we are already using OAuth (static token failed), continue with OAuth.
	if m.usingOAuth {
		token, err := m.oauthManager.GetToken(ctx)
		if err != nil {
			return "", fmt.Errorf("failed to get OAuth token: %w", err)
		}

		return token, nil
	}

	// Try static token first, but only if we have not tried it yet.
	if m.staticToken != "" && !m.staticTokenTried {
		m.staticTokenTried = true

		return m.staticToken, nil
	}

	// Fall back to OAuth.
	m.usingOAuth = true

	token, err := m.oauthManager.GetToken(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to get OAuth token: %w", err)
	}

	return token, nil
}

func (m *fallbackTokenManager) RefreshToken(ctx context.Context) error {
	// If static token needs refresh, switch to OAuth and get a fresh token.
	if !m.usingOAuth {
		m.usingOAuth = true
		// Get a fresh token instead of trying to refresh the static one.
		_, err := m.oauthManager.GetToken(ctx)
		if err != nil {
			return fmt.Errorf("failed to get OAuth token during refresh: %w", err)
		}

		return nil
	}

	err := m.oauthManager.RefreshToken(ctx)
	if err != nil {
		return fmt.Errorf("failed to refresh OAuth token: %w", err)
	}

	return nil
}

func (m *fallbackTokenManager) SetToken(token string, expiresAt time.Time) {
	if m.usingOAuth {
		m.oauthManager.SetToken(token, expiresAt)
	} else {
		m.staticToken = token
	}
}
