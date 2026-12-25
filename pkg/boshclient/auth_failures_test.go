package boshclient_test

import (
	"context"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/fivetwenty-io/boshapi/pkg/boshclient"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errShuttingDown = errors.New("the process is shutting down")

// hangingServer reads each request and answers none until the test ends.
func hangingServer(t *testing.T) *httptest.Server {
	t.Helper()

	release := make(chan struct{})

	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)

		<-release
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })

	return server
}

// authTargets returns a config whose token request goes to serverURL and one
// whose discovery does.
func authTargets(serverURL string, timeout time.Duration) map[string]boshapi.Config {
	return map[string]boshapi.Config{
		"token": {
			DirectorURL: "http://127.0.0.1:1", TokenURL: serverURL,
			ClientID: testClientID, ClientSecret: testClientSecret, HTTPTimeout: timeout,
		},
		"discovery": {
			DirectorURL: serverURL, ClientID: testClientID, ClientSecret: testClientSecret, HTTPTimeout: timeout,
		},
	}
}

func TestAnAuthTimeoutOfTheClientsOwnIsNotBlamedOnTheCaller(t *testing.T) {
	t.Parallel()

	for name, config := range authTargets(hangingServer(t).URL, 100*time.Millisecond) {
		_, err := newDirector(t, config).Deployments().List(context.Background(), nil)

		var authErr *boshapi.AuthError

		require.ErrorAs(t, err, &authErr, name)
		require.NoError(t, authErr.ContextErr, name)
		assert.NotContains(t, err.Error(), "context ended", name)
		assert.Contains(t, err.Error(), "HTTPTimeout", name)
	}
}

func TestHTTPTimeoutBoundsTheCallersOwnTransport(t *testing.T) {
	t.Parallel()

	server := hangingServer(t)
	transport := &http.Transport{}
	t.Cleanup(transport.CloseIdleConnections)

	configs := authTargets(server.URL, 100*time.Millisecond)
	configs["director"] = boshapi.Config{DirectorURL: server.URL, HTTPTimeout: 100 * time.Millisecond}

	for name, config := range configs {
		config.HTTPClient = &http.Client{Transport: transport}

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)

		_, err := newDirector(t, config).Deployments().List(ctx, nil)
		require.NoError(t, ctx.Err(), name+": only the caller's deadline ended the call")
		cancel()

		var timeout net.Error

		require.ErrorAs(t, err, &timeout, name)
		assert.True(t, timeout.Timeout(), name)
	}
}

func TestACancellationWithACauseIsStillACancellation(t *testing.T) {
	t.Parallel()

	server := hangingServer(t)

	configs := authTargets(server.URL, time.Minute)
	configs["director"] = boshapi.Config{DirectorURL: server.URL, HTTPTimeout: time.Minute}

	for name, config := range configs {
		director := newDirector(t, config)
		ctx, cancel := context.WithCancelCause(context.Background())
		stop := time.AfterFunc(50*time.Millisecond, func() { cancel(errShuttingDown) })

		// The first call ends in flight, and the second never starts.
		for _, moment := range []string{"in flight", "before the start"} {
			_, err := director.Deployments().List(ctx, nil)
			require.ErrorIs(t, err, context.Canceled, name+", "+moment)
			require.ErrorIs(t, err, errShuttingDown, name+", "+moment)
			assert.NotContains(t, err.Error(), "wrong client ID", name+", "+moment)

			var authErr *boshapi.AuthError
			if errors.As(err, &authErr) {
				require.ErrorIs(t, authErr.ContextErr, context.Canceled, name+", "+moment)
				assert.Contains(t, err.Error(), "context ended before authentication finished", name+", "+moment)
			}
		}

		stop.Stop()
	}
}

// slowTransport answers each request after a second, or fails when the
// request's context ends first, and counts the requests.
type slowTransport struct {
	hits   atomic.Int32
	status int
	body   string
}

func (s *slowTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	s.hits.Add(1)

	select {
	case <-time.After(time.Second):
	case <-req.Context().Done():
		return nil, req.Context().Err() //nolint:wrapcheck // a transport returns the context's own error
	}

	recorder := httptest.NewRecorder()
	recorder.WriteHeader(s.status)
	_, _ = recorder.WriteString(s.body)

	resp := recorder.Result()
	resp.Request = req

	return resp, nil
}

func TestCallersThatWaitShareAFailedAuthentication(t *testing.T) {
	t.Parallel()

	const callers = 20

	for name, base := range authTargets("https://auth.example.com", time.Minute) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				transport := &slowTransport{status: http.StatusForbidden, body: "refused"}
				config := base
				config.HTTPClient = &http.Client{Transport: transport}
				director := newDirector(t, config)
				start := time.Now()

				var group sync.WaitGroup

				for range callers {
					group.Go(func() {
						_, err := director.Deployments().List(context.Background(), nil)

						var authErr *boshapi.AuthError

						assert.ErrorAs(t, err, &authErr)
					})
				}

				group.Wait()
				assert.EqualValues(t, 1, transport.hits.Load(), "the waiters share one failure")
				assert.Equal(t, time.Second, time.Since(start))

				_, err := director.Deployments().List(context.Background(), nil)
				require.Error(t, err)
				assert.EqualValues(t, 2, transport.hits.Load(), "a later caller tries again")
			})
		})
	}
}

func TestAWaiterThatWantsRetriesDoesNotTakeASingleAttemptsFailure(t *testing.T) {
	t.Parallel()

	for name, base := range authTargets("https://auth.example.com", time.Minute) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				transport := &slowTransport{status: http.StatusServiceUnavailable, body: "restarting"}
				config := base
				config.HTTPClient = &http.Client{Transport: transport}
				config.RetryMax, config.RetryWaitMin, config.RetryWaitMax = 2, time.Millisecond, time.Millisecond
				director := newDirector(t, config)

				var group sync.WaitGroup

				group.Go(func() {
					_, err := director.Deployments().List(boshapi.WithoutRetries(context.Background()), nil)
					assert.Error(t, err)
				})
				synctest.Wait()

				group.Go(func() {
					_, err := director.Deployments().List(context.Background(), nil)
					assert.Error(t, err)
				})

				group.Wait()
				assert.EqualValues(t, 1+3, transport.hits.Load(), "the waiter made its own attempt and two retries")
			})
		})
	}
}

func TestHalfSetCredentialsAreRefused(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		config  boshapi.Config
		missing string
	}{
		"no client secret":                 {config: boshapi.Config{ClientID: "id"}, missing: "ClientSecret is empty"},
		"no client ID":                     {config: boshapi.Config{ClientSecret: "s3cret"}, missing: "ClientID is empty"},
		"no password":                      {config: boshapi.Config{Username: "admin"}, missing: "Password is empty"},
		"no username":                      {config: boshapi.Config{Password: "s3cret"}, missing: "Username is empty"},
		"half beside a whole pair":         {config: boshapi.Config{ClientID: "id", Username: "admin", Password: "s3cret"}, missing: "ClientSecret is empty"},
		"no client secret for a token URL": {config: boshapi.Config{ClientID: "id", TokenURL: "https://uaa.example.com"}, missing: "ClientSecret is empty"},
	}

	for name, test := range tests {
		test.config.DirectorURL = "https://bosh.example.com:25555"

		_, err := boshclient.New(context.Background(), &test.config)
		require.ErrorIs(t, err, boshapi.ErrInvalidAuthConfig, name)
		assert.Contains(t, err.Error(), test.missing, name)
		assert.NotContains(t, err.Error(), "s3cret", name)
	}

	// The first credentials set are the ones used, so what follows them in
	// the order does not matter.
	for name, config := range map[string]boshapi.Config{
		"an access token comes first":       {AccessToken: "token", ClientID: "id", Username: "admin"},
		"client credentials come before":    {ClientID: "id", ClientSecret: "s3cret", Username: "admin"},
		"no credentials at all are allowed": {},
	} {
		config.DirectorURL = "https://bosh.example.com:25555"

		_, err := boshclient.New(context.Background(), &config)
		require.NoError(t, err, name)
	}
}

func TestDiscoveryRefusesAPlainHTTPUAAFromAnHTTPSDirector(t *testing.T) {
	t.Parallel()

	uaa, tokens := answering(t, http.StatusOK, `{"access_token":"token","expires_in":3600}`)

	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		if req.URL.Path == infoPath {
			writeString(t, writer, `{"user_authentication":{"type":"uaa","options":{"url":"`+uaa.URL+`"}}}`)

			return
		}

		writeString(t, writer, `[]`)
	}))
	defer server.Close()

	config := boshapi.Config{
		DirectorURL: server.URL, ClientID: testClientID, ClientSecret: testClientSecret,
		CACert: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})),
	}

	_, err := newDirector(t, config).Deployments().List(context.Background(), nil)

	var authErr *boshapi.AuthError

	require.ErrorAs(t, err, &authErr)
	assert.Equal(t, boshapi.AuthStageDiscovery, authErr.Stage)
	assert.Contains(t, err.Error(), "TokenURL")
	assert.Contains(t, err.Error(), uaa.URL)
	assert.Zero(t, tokens.Load(), "the secret never leaves over plain HTTP")

	// An explicit TokenURL is the caller's own choice.
	config.TokenURL = uaa.URL + tokenPath

	_, err = newDirector(t, config).Deployments().List(context.Background(), nil)
	require.NoError(t, err)
	assert.EqualValues(t, 1, tokens.Load())
}
