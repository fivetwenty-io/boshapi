package boshclient

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/fivetwenty-io/boshapi/internal/client"
	"github.com/fivetwenty-io/boshapi/internal/redact"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
)

// New creates a new BOSH Director API client. It sends no request: when the
// config calls for it, the first request that needs credentials reads how
// the director authenticates. New works on a copy of config, so it never
// changes the caller's struct. A DirectorURL with no scheme gets https://,
// and a trailing slash is dropped. One that cannot be used whole returns an
// error that wraps boshapi.ErrInvalidDirectorURL.
func New(ctx context.Context, config *boshapi.Config) (boshapi.Client, error) {
	if config == nil {
		return nil, boshapi.ErrConfigRequired
	}

	if config.DirectorURL == "" {
		return nil, boshapi.ErrDirectorURLRequired
	}

	own := *config

	directorURL, err := normalizeDirectorURL(own.DirectorURL)
	if err != nil {
		return nil, err
	}

	own.DirectorURL = directorURL

	c, err := client.New(ctx, &own)
	if err != nil {
		return nil, fmt.Errorf("failed to create client: %w", err)
	}

	return c, nil
}

// startsWithScheme matches a URL that names its scheme, whatever it is.
var startsWithScheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://`)

// normalizeDirectorURL returns raw as scheme://host, with any port and user
// information kept, and with https:// added when raw names no scheme. Every
// request sets its own path and query, so a URL that has more than that is
// refused instead of being sent somewhere the caller did not mean. No error
// shows the user information, a query, or a fragment.
func normalizeDirectorURL(raw string) (string, error) {
	if !startsWithScheme.MatchString(raw) {
		raw = "https://" + raw
	}

	hint := ""
	if strings.Contains(raw, "@") {
		hint = ". If the username or the password in it has a character such as /, ?, #, %, or @, percent-encode it"
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%w: %s%s", boshapi.ErrInvalidDirectorURL, redact.ParseFailure(raw, err), hint)
	}

	var problem string

	switch {
	case parsed.Scheme != "http" && parsed.Scheme != "https":
		problem = fmt.Sprintf("has the scheme %q, and a director is reached over https or http", parsed.Scheme)
	case parsed.Hostname() == "":
		problem = "names no host"
	case parsed.Path != "" && parsed.Path != "/":
		problem = "has a path, which no request would carry, because the client sends each request to a path " +
			"of its own at the root of the host"
	case parsed.RawQuery != "" || parsed.ForceQuery:
		problem = "has a query, which no request would carry"
	case parsed.Fragment != "" || strings.Contains(raw, "#"):
		problem = "has a fragment, which no request would carry"
	default:
		return (&url.URL{Scheme: parsed.Scheme, User: parsed.User, Host: parsed.Host}).String(), nil
	}

	return "", fmt.Errorf("%w: %s %s. Give only the scheme, the host, and the port, "+
		"such as https://bosh.example.com:25555%s", boshapi.ErrInvalidDirectorURL, redact.Director(raw), problem, hint)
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
