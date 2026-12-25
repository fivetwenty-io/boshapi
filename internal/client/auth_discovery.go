package client

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync/atomic"

	"github.com/fivetwenty-io/boshapi/internal/auth"
	"github.com/fivetwenty-io/boshapi/internal/redact"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
)

// User authentication types a director's GET /info can name.
const (
	authTypeUAA   = "uaa"
	authTypeBasic = "basic"
)

// authDiscovery finds out how the director authenticates, the first time a
// request needs credentials. It reads GET /info without credentials, under
// the context of that request, through the client's own transport, so a
// private CA is trusted. The credentials it finds are kept for the life of
// the client. A discovery that fails, including one whose context ended, is
// not kept, so the next request tries again, and nothing falls back to
// another kind of credentials. Requests that were waiting for a discovery that
// failed share its error, unless it failed because its context ended, or it
// ran without retries and the waiting request allows them.
type authDiscovery struct {
	discoveryConfig

	// state holds the discovered credentials once discovery succeeds.
	// Requests read it while the first discovery may still be writing it.
	state atomic.Pointer[auth.Credentials]
	// slot lets one discovery run at a time. A caller waits for it only as
	// long as its own context lasts.
	slot chan struct{}
	// failures shares a failed discovery with the callers that waited for it.
	failures auth.Failures
}

// discoveryConfig is what an authDiscovery needs to know.
type discoveryConfig struct {
	director string
	clientID string
	secret   string
	// allowBasic sends the client ID and secret as HTTP Basic when the
	// director takes HTTP Basic. Only AuthDiscover allows it.
	allowBasic bool
	// readInfo reads the director's GET /info without credentials.
	readInfo func(ctx context.Context) (*boshapi.Info, error)
	// newTokens returns the token manager for a UAA token URL.
	newTokens func(tokenURL string) auth.TokenManager
	logger    boshapi.Logger
}

func newAuthDiscovery(config discoveryConfig) *authDiscovery {
	return &authDiscovery{discoveryConfig: config, slot: make(chan struct{}, 1)}
}

// credentials returns the discovered credentials, discovering them under
// ctx when no discovery has succeeded yet. A caller whose context has ended
// never starts a discovery.
func (d *authDiscovery) credentials(ctx context.Context) (*auth.Credentials, error) {
	if creds := d.state.Load(); creds != nil {
		return creds, nil
	}

	mark := d.failures.Mark()

	err := d.acquire(ctx)
	if err != nil {
		return nil, err
	}

	defer d.release()

	// Another caller may have finished a discovery while this one waited.
	if creds := d.state.Load(); creds != nil {
		return creds, nil
	}

	err = d.failures.Since(ctx, mark)
	if err != nil {
		return nil, err //nolint:wrapcheck // it is the AuthError of the discovery that failed
	}

	creds, err := d.discover(ctx)
	if err != nil {
		d.failures.Record(ctx, err)

		return nil, err
	}

	d.state.Store(creds)

	return creds, nil
}

// acquire takes the slot, or returns an AuthError wrapping the context error
// when ctx ends first.
func (d *authDiscovery) acquire(ctx context.Context) error {
	if ctx.Err() != nil {
		return d.failure(ctx, context.Cause(ctx))
	}

	select {
	case d.slot <- struct{}{}:
	case <-ctx.Done():
		return d.failure(ctx, context.Cause(ctx))
	}

	// Both cases may have been ready, and select picks one at random.
	if ctx.Err() != nil {
		d.release()

		return d.failure(ctx, context.Cause(ctx))
	}

	return nil
}

func (d *authDiscovery) release() {
	<-d.slot
}

// discover reads GET /info and returns the credentials it calls for.
func (d *authDiscovery) discover(ctx context.Context) (*auth.Credentials, error) {
	info, err := d.readInfo(ctx)
	if err != nil {
		return nil, d.failure(ctx, err)
	}

	// An answer that came after the context ended is not kept, because the
	// caller has already been told its request failed.
	if ctx.Err() != nil {
		return nil, d.failure(ctx, context.Cause(ctx))
	}

	userAuth := info.UserAuthentication

	switch userAuth.Type {
	case authTypeUAA:
		return d.uaaCredentials(userAuth.Options.URL)
	case authTypeBasic:
		return d.basicCredentials()
	default:
		return nil, &boshapi.AuthError{
			Stage:    boshapi.AuthStageDiscovery,
			Director: d.director,
			Description: fmt.Sprintf("the director's user_authentication type is %q, "+
				"but this client supports only %q and %q", userAuth.Type, authTypeUAA, authTypeBasic),
		}
	}
}

func (d *authDiscovery) uaaCredentials(uaaURL string) (*auth.Credentials, error) {
	if uaaURL == "" {
		return nil, &boshapi.AuthError{
			Stage:       boshapi.AuthStageDiscovery,
			Director:    d.director,
			Description: "the director's user_authentication type is \"uaa\", but it gives no options.url for UAA",
			Err:         boshapi.ErrNoUAAEndpoint,
		}
	}

	if hasScheme(uaaURL, "http") && hasScheme(d.director, "https") {
		return nil, &boshapi.AuthError{
			Stage:    boshapi.AuthStageDiscovery,
			Director: d.director,
			Description: "the director is reached over https, but it names a UAA at " + redact.URL(uaaURL) +
				", and a token request over plain http would send the client secret unencrypted. If that UAA " +
				"is the right one, set Config.TokenURL to its /oauth/token endpoint, with Config.Auth left " +
				"at AuthFromConfig, to use it anyway",
		}
	}

	tokenURL := strings.TrimSuffix(uaaURL, "/") + "/oauth/token"
	d.log("the director authenticates with UAA", map[string]interface{}{"token_url": redact.URL(tokenURL)})

	return &auth.Credentials{Tokens: d.newTokens(tokenURL)}, nil
}

func (d *authDiscovery) basicCredentials() (*auth.Credentials, error) {
	if !d.allowBasic {
		return nil, &boshapi.AuthError{
			Stage:    boshapi.AuthStageDiscovery,
			Director: d.director,
			Description: "the director's user_authentication type is \"basic\", but ClientID and ClientSecret " +
				"are UAA client credentials. Set Config.Auth to AuthDiscover to send them as HTTP Basic, " +
				"or set Username and Password instead",
		}
	}

	d.log("the director authenticates with HTTP Basic", map[string]interface{}{})

	return &auth.Credentials{Username: d.clientID, Password: d.secret}, nil
}

// hasScheme reports whether rawURL can be parsed and has the given scheme.
func hasScheme(rawURL, scheme string) bool {
	parsed, err := url.Parse(rawURL)

	return err == nil && parsed.Scheme == scheme
}

// failure returns the AuthError for a discovery that did not finish because
// of err, and says whether the caller's context had ended.
func (d *authDiscovery) failure(ctx context.Context, err error) *boshapi.AuthError {
	return &boshapi.AuthError{
		Stage:      boshapi.AuthStageDiscovery,
		Director:   d.director,
		ContextErr: ctx.Err(),
		Err:        auth.WithContextErr(ctx, err),
	}
}

func (d *authDiscovery) log(msg string, fields map[string]interface{}) {
	if d.logger == nil {
		return
	}

	fields["director"] = d.director
	d.logger.Debug(msg, fields)
}
