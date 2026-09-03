package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Static errors.
var (
	ErrNoValidCredentials       = errors.New("no valid credentials available for token refresh")
	ErrTokenRequestFailed       = errors.New("token request failed")
	ErrTokenRequestStatusFailed = errors.New("token request failed with status")
)

// DefaultHTTPTimeout for token requests.
const defaultHTTPTimeout = 30 * time.Second

// grantTypeFormKey is the OAuth2 token-request form field naming the grant
// type (client_credentials, password, or refresh_token).
const grantTypeFormKey = "grant_type"

// OAuth2Config represents OAuth2 configuration.
type OAuth2Config struct {
	TokenURL     string
	ClientID     string
	ClientSecret string
	Username     string
	Password     string
	RefreshToken string
	AccessToken  string
	Scopes       []string
	HTTPClient   *http.Client
}

// OAuth2TokenManager implements TokenManager using OAuth2.
type OAuth2TokenManager struct {
	config *OAuth2Config
	store  *TokenStore
}

// NewOAuth2TokenManager creates a new OAuth2 token manager.
func NewOAuth2TokenManager(config *OAuth2Config) *OAuth2TokenManager {
	if config.HTTPClient == nil {
		config.HTTPClient = &http.Client{
			Timeout: defaultHTTPTimeout,
		}
	}

	manager := &OAuth2TokenManager{
		config: config,
		store:  NewTokenStore(),
	}

	if config.AccessToken != "" {
		manager.store.Set(&Token{
			AccessToken: config.AccessToken,
			TokenType:   "bearer",
		})
	}

	return manager
}

// GetToken returns a valid access token, refreshing if necessary.
func (m *OAuth2TokenManager) GetToken(ctx context.Context) (string, error) {
	token := m.store.Get()

	if token != nil && token.Valid() {
		return token.AccessToken, nil
	}

	return m.refreshToken(ctx)
}

// RefreshToken forces a token refresh.
func (m *OAuth2TokenManager) RefreshToken(ctx context.Context) error {
	_, err := m.refreshToken(ctx)

	return err
}

// SetToken manually sets the access token.
func (m *OAuth2TokenManager) SetToken(token string, expiresAt time.Time) {
	m.store.Set(&Token{
		AccessToken: token,
		TokenType:   "bearer",
		ExpiresAt:   expiresAt,
	})
}

// refreshToken performs the actual token refresh/acquisition.
func (m *OAuth2TokenManager) refreshToken(ctx context.Context) (string, error) {
	token := m.store.Get()

	var (
		newToken *Token
		err      error
	)

	switch {
	case token != nil && token.RefreshToken != "":
		newToken, err = m.doRefreshTokenGrant(ctx, token.RefreshToken)
	case m.config.RefreshToken != "":
		newToken, err = m.doRefreshTokenGrant(ctx, m.config.RefreshToken)
	case m.config.ClientID != "" && m.config.ClientSecret != "":
		newToken, err = m.doClientCredentialsGrant(ctx)
	case m.config.Username != "" && m.config.Password != "":
		newToken, err = m.doPasswordGrant(ctx)
	default:
		return "", ErrNoValidCredentials
	}

	if err != nil {
		return "", err
	}

	if newToken.ExpiresIn > 0 {
		newToken.ExpiresAt = time.Now().Add(time.Duration(newToken.ExpiresIn) * time.Second)
	}

	m.store.Set(newToken)

	return newToken.AccessToken, nil
}

func (m *OAuth2TokenManager) doClientCredentialsGrant(ctx context.Context) (*Token, error) {
	data := url.Values{
		grantTypeFormKey: {"client_credentials"},
	}

	if len(m.config.Scopes) > 0 {
		data.Set("scope", strings.Join(m.config.Scopes, " "))
	}

	return m.doTokenRequest(ctx, data)
}

func (m *OAuth2TokenManager) doPasswordGrant(ctx context.Context) (*Token, error) {
	data := url.Values{
		grantTypeFormKey: {"password"},
		"username":       {m.config.Username},
		"password":       {m.config.Password},
	}

	if len(m.config.Scopes) > 0 {
		data.Set("scope", strings.Join(m.config.Scopes, " "))
	}

	return m.doTokenRequest(ctx, data)
}

func (m *OAuth2TokenManager) doRefreshTokenGrant(ctx context.Context, refreshToken string) (*Token, error) {
	data := url.Values{
		grantTypeFormKey: {"refresh_token"},
		"refresh_token":  {refreshToken},
	}

	return m.doTokenRequest(ctx, data)
}

func (m *OAuth2TokenManager) doTokenRequest(ctx context.Context, data url.Values) (*Token, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.config.TokenURL, strings.NewReader(data.Encode()))
	if err != nil {
		return nil, fmt.Errorf("creating token request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	if m.config.ClientID != "" {
		req.SetBasicAuth(m.config.ClientID, m.config.ClientSecret)
	}

	resp, err := m.config.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("executing token request: %w", err)
	}

	defer func() {
		err := resp.Body.Close()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to close response body: %v\n", err)
		}
	}()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading token response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		var errResp struct {
			Error            string `json:"error"`
			ErrorDescription string `json:"error_description"`
		}

		err := json.Unmarshal(body, &errResp)
		if err == nil && errResp.Error != "" {
			return nil, fmt.Errorf("%w: %s - %s", ErrTokenRequestFailed, errResp.Error, errResp.ErrorDescription)
		}

		return nil, fmt.Errorf("%w %d: %s", ErrTokenRequestStatusFailed, resp.StatusCode, string(body))
	}

	var token Token

	err = json.Unmarshal(body, &token)
	if err != nil {
		return nil, fmt.Errorf("parsing token response: %w", err)
	}

	return &token, nil
}

// UAATokenManager provides UAA-specific token management for BOSH.
type UAATokenManager struct {
	*OAuth2TokenManager
	uaaURL string
}

// NewUAATokenManager creates a token manager for UAA.
func NewUAATokenManager(uaaURL, clientID, clientSecret string) *UAATokenManager {
	tokenURL := strings.TrimSuffix(uaaURL, "/") + "/oauth/token"

	return &UAATokenManager{
		OAuth2TokenManager: NewOAuth2TokenManager(&OAuth2Config{
			TokenURL:     tokenURL,
			ClientID:     clientID,
			ClientSecret: clientSecret,
			Scopes:       []string{"bosh.admin"},
		}),
		uaaURL: uaaURL,
	}
}
