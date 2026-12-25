package boshclient_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTheDebugLogHidesCredentialsInResponseHeaders(t *testing.T) {
	t.Parallel()

	const token = "TOKENSECRET"

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		writer.Header().Set("Set-Cookie", "session=COOKIESECRET")
		writer.Header().Set("X-Echo", req.Header.Get("Authorization"))
		writer.Header().Set("X-Kept", "kept-value")
		writeString(t, writer, `[]`)
	}))
	defer server.Close()

	calls := map[string]func(boshapi.Client) error{
		"request": func(director boshapi.Client) error {
			_, err := director.Deployments().List(context.Background(), nil)

			return err //nolint:wrapcheck // the test reads the client's own error
		},
		"download": func(director boshapi.Client) error {
			body, err := director.Resources().Download(context.Background(), "abc")
			if err != nil {
				return err //nolint:wrapcheck // the test reads the client's own error
			}

			return body.Close() //nolint:wrapcheck // the test reads the client's own error
		},
	}

	for name, call := range calls {
		logger := &recordingLogger{}
		require.NoError(t, call(newDirector(t, boshapi.Config{
			DirectorURL: server.URL, AccessToken: token, Logger: logger, Debug: true,
		})), name)

		assert.Contains(t, logger.text(), "kept-value", name)
		assert.Contains(t, logger.text(), "Set-Cookie:[REDACTED]", name)
		assert.NotContains(t, logger.text(), "COOKIESECRET", name)
		assert.NotContains(t, logger.text(), token, name)
	}
}

var errCloseFailed = errors.New("close failed")

// failingCloser is a body whose Close fails.
type failingCloser struct {
	io.Reader
}

func (failingCloser) Close() error { return errCloseFailed }

// failingCloseTransport hands out bodies whose Close fails.
type failingCloseTransport struct{}

func (failingCloseTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	recorder := httptest.NewRecorder()
	_, _ = recorder.WriteString(`[]`)

	resp := recorder.Result()
	resp.Request = req
	resp.Body = failingCloser{Reader: resp.Body}

	return resp, nil
}

func TestAFailedBodyCloseGoesToTheLogger(t *testing.T) {
	t.Parallel()

	logger := &recordingLogger{}

	_, err := newDirector(t, boshapi.Config{
		DirectorURL: "https://bosh.example.com", Logger: logger,
		HTTPClient: &http.Client{Transport: failingCloseTransport{}},
	}).Deployments().List(context.Background(), nil)
	require.NoError(t, err)
	assert.Contains(t, logger.text(), "warn failed to close response body")
	assert.Contains(t, logger.text(), errCloseFailed.Error())
}

func TestAFailedCallLeavesTheCallersIdleConnectionsOpen(t *testing.T) {
	t.Parallel()

	var conns atomic.Int32

	server := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writeString(t, writer, `[]`)
	}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			conns.Add(1)
		}
	}
	server.Start()

	defer server.Close()

	transport := &http.Transport{}
	defer transport.CloseIdleConnections()

	mine := &http.Client{Transport: transport}

	get := func() {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
		require.NoError(t, err)

		resp, err := mine.Do(req)
		require.NoError(t, err)

		_, err = io.Copy(io.Discard, resp.Body)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
	}

	get()

	for name, config := range map[string]boshapi.Config{
		"director": {},
		"token":    {TokenURL: "http://127.0.0.1:1", ClientID: testClientID, ClientSecret: testClientSecret},
	} {
		config.DirectorURL, config.HTTPClient = "http://127.0.0.1:1", mine

		director := newDirector(t, config)

		_, err := director.Deployments().List(context.Background(), nil)
		require.Error(t, err, name)

		_, err = director.Resources().Download(context.Background(), "abc")
		require.Error(t, err, name)

		_, err = director.VMs().ListDetailed(context.Background(), "cf")
		require.Error(t, err, name)

		get()
		assert.EqualValues(t, 1, conns.Load(), name+": the caller's idle connection was closed")
	}

	assert.Same(t, transport, mine.Transport, "the caller's client keeps its transport")
}
