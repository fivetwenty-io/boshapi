package boshclient_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// uaaAndDirector serves a token endpoint and the deployments of a director,
// and keeps the User-Agent of the director request.
func uaaAndDirector(t *testing.T, userAgent *atomic.Value) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/oauth/token" {
			writeString(t, writer, `{"access_token":"issued","token_type":"bearer","expires_in":3600}`)

			return
		}

		userAgent.Store(req.UserAgent())
		writeString(t, writer, `[]`)
	}))
	t.Cleanup(server.Close)

	return server
}

func TestLoggerDebugAndUserAgentReachTheRequests(t *testing.T) {
	t.Parallel()

	for name, debug := range map[string]bool{"debug on": true, "debug off": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var userAgent atomic.Value

			server := uaaAndDirector(t, &userAgent)
			logger := &recordingLogger{}

			_, err := newDirector(t, boshapi.Config{
				DirectorURL: server.URL, TokenURL: server.URL + "/oauth/token",
				ClientID: testClientID, ClientSecret: testClientSecret,
				Logger: logger, Debug: debug, UserAgent: "wiring-test/1.2",
			}).Deployments().List(context.Background(), nil)
			require.NoError(t, err)

			assert.Equal(t, "wiring-test/1.2", userAgent.Load())
			// The token manager logs with or without Debug.
			assert.Contains(t, logger.text(), "debug requesting a UAA token")
			assert.Contains(t, logger.text(), "debug received a UAA token")

			if debug {
				assert.Contains(t, logger.text(), "debug HTTP Request")
				assert.Contains(t, logger.text(), "debug HTTP Response")
			} else {
				assert.NotContains(t, logger.text(), "HTTP Request")
				assert.NotContains(t, logger.text(), "HTTP Response")
			}
		})
	}
}

// UAA asks for an hour between attempts, so the token arrives in time only if
// the configured maximum caps the token request's backoff. The default cap is
// longer than the deadline.
func TestRetryWaitMaxCapsTheTokenRequestBackoff(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/oauth/token" {
			writeString(t, writer, `[]`)

			return
		}

		if attempts.Add(1) == 1 {
			writer.Header().Set("Retry-After", "3600")
			writer.WriteHeader(http.StatusServiceUnavailable)

			return
		}

		writeString(t, writer, `{"access_token":"issued","token_type":"bearer","expires_in":3600}`)
	}))
	t.Cleanup(server.Close)

	director := newDirector(t, boshapi.Config{
		DirectorURL: server.URL, TokenURL: server.URL + "/oauth/token",
		ClientID: testClientID, ClientSecret: testClientSecret,
		RetryMax: 1, RetryWaitMin: time.Millisecond, RetryWaitMax: time.Millisecond,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := director.Deployments().List(ctx, nil)

	require.NoError(t, err)
	assert.EqualValues(t, 2, attempts.Load())
}
