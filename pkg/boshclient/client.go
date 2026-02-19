package boshclient

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/fivetwenty-io/boshapi/v1/internal/client"
	"github.com/fivetwenty-io/boshapi/v1/pkg/boshapi"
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

	// If we need OAuth2 auth and don't have a token URL, discover the UAA endpoint
	if needsOAuthDiscovery(config) && config.TokenURL == "" {
		uaaURL, err := discoverUAAEndpoint(ctx, directorURL, config.SkipTLSVerify)
		if err != nil {
			return nil, fmt.Errorf("discovering UAA endpoint: %w", err)
		}

		config.TokenURL = strings.TrimSuffix(uaaURL, "/") + "/oauth/token"
	}

	c, err := client.New(ctx, config)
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
func discoverUAAEndpoint(ctx context.Context, directorURL string, skipTLS bool) (string, error) {
	httpClient := createDiscoveryHTTPClient(skipTLS)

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

		return "", fmt.Errorf("director info request failed with status %d: %s", resp.StatusCode, string(body))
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

// createDiscoveryHTTPClient creates an HTTP client for UAA endpoint discovery.
func createDiscoveryHTTPClient(skipTLS bool) *http.Client {
	httpClient := &http.Client{
		Timeout: boshapi.DefaultHTTPTimeout,
	}

	if skipTLS {
		httpClient.Transport = &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // #nosec G402 -- Development use only
		}
	}

	return httpClient
}

// NewWithToken creates a new client with a static access token.
func NewWithToken(ctx context.Context, directorURL, token string) (boshapi.Client, error) {
	return New(ctx, &boshapi.Config{
		DirectorURL: directorURL,
		AccessToken: token,
	})
}

// NewWithClientCredentials creates a new client using OAuth2 client credentials.
func NewWithClientCredentials(ctx context.Context, directorURL, clientID, clientSecret string) (boshapi.Client, error) {
	return New(ctx, &boshapi.Config{
		DirectorURL:  directorURL,
		ClientID:     clientID,
		ClientSecret: clientSecret,
	})
}

// NewWithBasicAuth creates a new client using HTTP Basic Authentication.
func NewWithBasicAuth(ctx context.Context, directorURL, username, password string) (boshapi.Client, error) {
	return New(ctx, &boshapi.Config{
		DirectorURL: directorURL,
		Username:    username,
		Password:    password,
	})
}
