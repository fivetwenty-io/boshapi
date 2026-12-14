package boshclient_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/fivetwenty-io/boshapi/pkg/boshclient"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Values the HTTP client tests share.
const (
	httpClientTestToken = "token"
	infoPath            = "/info"
	tokenPath           = "/oauth/token"
)

// recordingTransport records the path of every request it carries and passes
// each one to next.
type recordingTransport struct {
	next  http.RoundTripper
	mu    sync.Mutex
	paths []string
}

func (r *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	r.paths = append(r.paths, req.URL.Path)
	r.mu.Unlock()

	return r.next.RoundTrip(req) //nolint:wrapcheck // a test double passes the answer on as it is
}

func (r *recordingTransport) seen() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]string(nil), r.paths...)
}

// uaaDirector starts a director that names itself as its UAA, so one server
// answers the discovery, token, and API requests of an AuthDiscover client.
func uaaDirector(t *testing.T) *httptest.Server {
	t.Helper()

	var server *httptest.Server

	server = httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case infoPath:
			writeString(t, writer, `{"user_authentication":{"type":"uaa","options":{"url":"`+server.URL+`"}}}`)
		case tokenPath:
			writeString(t, writer, `{"access_token":"token","token_type":"bearer","expires_in":3600}`)
		case "/tasks/7":
			writeString(t, writer, `{"id":7,"state":"done"}`)
		default:
			http.NotFound(writer, req)
		}
	}))
	server.Start()

	return server
}

func TestHTTPClientCarriesDirectorDiscoveryAndTokenRequests(t *testing.T) {
	t.Parallel()

	server := uaaDirector(t)
	defer server.Close()

	recorder := &recordingTransport{next: http.DefaultTransport}

	director, err := boshclient.New(context.Background(), &boshapi.Config{
		DirectorURL:  server.URL,
		ClientID:     testClientID,
		ClientSecret: testClientSecret,
		Auth:         boshapi.AuthDiscover,
		HTTPClient:   &http.Client{Transport: recorder},
	})
	require.NoError(t, err)

	task, err := director.Tasks().Get(context.Background(), 7)
	require.NoError(t, err)
	assert.Equal(t, 7, task.ID)

	assert.Equal(t, []string{infoPath, tokenPath, "/tasks/7"}, recorder.seen(),
		"discovery, the token request, and the API call all use the caller's client")
}

func TestHTTPClientTrustsWhatTheCallersTransportTrusts(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writeString(t, writer, `{"id":7,"state":"done"}`)
	}))
	defer server.Close()

	// With no HTTPClient the director's certificate is unknown, because
	// the system roots do not hold the test server's CA.
	plain, err := boshclient.New(context.Background(), &boshapi.Config{DirectorURL: server.URL, AccessToken: httpClientTestToken})
	require.NoError(t, err)

	_, err = plain.Tasks().Get(context.Background(), 7)
	require.Error(t, err)

	director, err := boshclient.New(context.Background(), &boshapi.Config{
		DirectorURL: server.URL,
		AccessToken: httpClientTestToken,
		HTTPClient:  server.Client(),
	})
	require.NoError(t, err)

	task, err := director.Tasks().Get(context.Background(), 7)
	require.NoError(t, err)
	assert.Equal(t, 7, task.ID)
}

func TestHTTPClientReachesAGetThatStartsATask(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Location", "/tasks/9")
		writer.WriteHeader(http.StatusFound)
	}))
	defer server.Close()

	var dials atomic.Int32

	transport := http.DefaultTransport.(*http.Transport).Clone() //nolint:forcetypeassert // the default is an *http.Transport
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		dials.Add(1)

		return (&net.Dialer{}).DialContext(ctx, network, address)
	}

	director, err := boshclient.New(context.Background(), &boshapi.Config{
		DirectorURL: server.URL,
		AccessToken: httpClientTestToken,
		HTTPClient:  &http.Client{Transport: transport},
	})
	require.NoError(t, err)

	task, err := director.VMs().ListDetailed(context.Background(), "cf")
	require.NoError(t, err)
	assert.Equal(t, 9, task.ID)
	assert.Equal(t, int32(1), dials.Load(), "the task-creating GET dials through the caller's transport")
}

func TestHTTPClientIsNeverChangedAndNeverFollowsARedirect(t *testing.T) {
	t.Parallel()

	var elsewhere atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/elsewhere" {
			elsewhere.Add(1)

			return
		}

		writer.Header().Set("Location", "/elsewhere")
		writer.WriteHeader(http.StatusTemporaryRedirect)
	}))
	defer server.Close()

	followRedirects := func(*http.Request, []*http.Request) error { return nil }
	callers := &http.Client{Timeout: 5 * time.Second, CheckRedirect: followRedirects}

	director, err := boshclient.New(context.Background(), &boshapi.Config{
		DirectorURL: server.URL,
		AccessToken: httpClientTestToken,
		HTTPClient:  callers,
	})
	require.NoError(t, err)

	_, err = director.Tasks().Get(context.Background(), 7)

	var redirectErr *boshapi.RedirectError

	require.ErrorAs(t, err, &redirectErr)
	assert.Zero(t, elsewhere.Load(), "the client never follows a redirect")
	assert.Equal(t, 5*time.Second, callers.Timeout, "the caller's client keeps its timeout")
	assert.NotNil(t, callers.CheckRedirect, "the caller's client keeps its redirect policy")
}

func TestHTTPClientTimeoutRules(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		<-release
	}))

	defer server.Close()
	defer close(release)

	tests := map[string]*boshapi.Config{
		"HTTPTimeout applies when the client has none": {
			HTTPTimeout: 100 * time.Millisecond,
			HTTPClient:  &http.Client{},
		},
		"the client's own timeout wins over HTTPTimeout": {
			HTTPTimeout: time.Minute,
			HTTPClient:  &http.Client{Timeout: 100 * time.Millisecond},
		},
	}

	for name, config := range tests {
		config.DirectorURL = server.URL
		config.AccessToken = httpClientTestToken

		director, err := boshclient.New(context.Background(), config)
		require.NoError(t, err, name)

		_, err = director.Tasks().Get(context.Background(), 7)

		var transportErr *boshapi.TransportError

		require.ErrorAs(t, err, &transportErr, name)
		assert.True(t, transportErr.Timeout, name)
	}
}

func TestHTTPClientRefusesTLSSettingsItWouldIgnore(t *testing.T) {
	t.Parallel()

	tests := map[string]*boshapi.Config{
		"CACert":        {CACert: "-----BEGIN CERTIFICATE-----"},
		"SkipTLSVerify": {SkipTLSVerify: true},
	}

	for name, config := range tests {
		config.DirectorURL = "https://director.example.com:25555"
		config.HTTPClient = &http.Client{}

		_, err := boshclient.New(context.Background(), config)
		require.ErrorIs(t, err, boshapi.ErrInvalidHTTPConfig, name)
		assert.Contains(t, err.Error(), name, "the error names the field it refuses")
	}
}
