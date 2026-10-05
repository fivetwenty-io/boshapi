package boshclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/fivetwenty-io/boshapi/internal/client"
	boshhttp "github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
)

// New creates a new BOSH Director API client with automatic UAA discovery.
func New(ctx context.Context, config *boshapi.Config) (boshapi.Client, error) {
	if config == nil {
		return nil, boshapi.ErrConfigRequired
	}

	if config.DirectorURL == "" {
		return nil, boshapi.ErrDirectorURLRequired
	}

	// Normalize Director URL
	directorURL := strings.TrimSuffix(config.DirectorURL, "/")
	if !strings.HasPrefix(directorURL, "http://") && !strings.HasPrefix(directorURL, "https://") {
		directorURL = "https://" + directorURL
	}

	config.DirectorURL = directorURL

	// One TLS-aware transport serves discovery, token, and director requests.
	clients, err := boshhttp.NewClients(config)
	if err != nil {
		return nil, fmt.Errorf("building HTTP transport for director %s: %w", directorURL, err)
	}

	// If we need OAuth2 auth and don't have a token URL, discover the UAA endpoint
	if needsOAuthDiscovery(config) && config.TokenURL == "" {
		uaaURL, err := discoverUAAEndpoint(ctx, directorURL, clients.JSON)
		if err != nil {
			return nil, fmt.Errorf("discovering UAA endpoint: %w", err)
		}

		config.TokenURL = strings.TrimSuffix(uaaURL, "/") + "/oauth/token"
	}

	c, err := client.NewWithClients(config, clients)
	if err != nil {
		return nil, fmt.Errorf("failed to create client: %w", err)
	}

	return c, nil
}

// needsOAuthDiscovery checks if OAuth2 token URL discovery is needed.
func needsOAuthDiscovery(config *boshapi.Config) bool {
	return config.AccessToken == "" && config.ClientID != "" && config.ClientSecret != ""
}

// discoverUAAEndpoint discovers the UAA endpoint from the Director's /info endpoint.
func discoverUAAEndpoint(ctx context.Context, directorURL string, httpClient *http.Client) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, directorURL+"/info", nil)
	if err != nil {
		return "", fmt.Errorf("creating request: %w", err)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("getting director info: %w", err)
	}

	defer func() {
		err := resp.Body.Close()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to close response body: %v\n", err)
		}
	}()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)

		return "", fmt.Errorf("%w: status %d: %s", boshapi.ErrDirectorInfoRequest, resp.StatusCode, body)
	}

	var info struct {
		UserAuthentication struct {
			Type    string `json:"type"`
			Options struct {
				URL string `json:"url"`
			} `json:"options"`
		} `json:"user_authentication"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return "", fmt.Errorf("parsing director info: %w", err)
	}

	uaaURL := info.UserAuthentication.Options.URL
	if uaaURL == "" {
		return "", boshapi.ErrNoUAAEndpoint
	}

	return uaaURL, nil
}

// constructorRetries is the RetryMax the convenience constructors set: one
// attempt and up to three retries, which suits most directors.
const constructorRetries = 3

// NewWithToken creates a new client with a static access token. It sets
// RetryMax to 3; use New with a Config to choose another value.
func NewWithToken(ctx context.Context, directorURL, token string) (boshapi.Client, error) {
	return New(ctx, &boshapi.Config{
		DirectorURL: directorURL,
		AccessToken: token,
		RetryMax:    constructorRetries,
	})
}

// NewWithClientCredentials creates a new client using OAuth2 client
// credentials. It sets RetryMax to 3; use New with a Config to choose
// another value.
func NewWithClientCredentials(ctx context.Context, directorURL, clientID, clientSecret string) (boshapi.Client, error) {
	return New(ctx, &boshapi.Config{
		DirectorURL:  directorURL,
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RetryMax:     constructorRetries,
	})
}

// NewWithBasicAuth creates a new client using HTTP Basic Authentication. It
// sets RetryMax to 3; use New with a Config to choose another value.
func NewWithBasicAuth(ctx context.Context, directorURL, username, password string) (boshapi.Client, error) {
	return New(ctx, &boshapi.Config{
		DirectorURL: directorURL,
		Username:    username,
		Password:    password,
		RetryMax:    constructorRetries,
	})
}
