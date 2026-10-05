package boshclient_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/fivetwenty-io/boshapi/pkg/boshclient"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Client credentials the tests configure.
const (
	testClientID     = "client-id"
	testClientSecret = "client-secret"
)

func TestNewMakesNoRequests(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		writer.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	configs := map[string]*boshapi.Config{
		"client credentials": {DirectorURL: server.URL, ClientID: testClientID, ClientSecret: testClientSecret},
		"discover":           {DirectorURL: server.URL, ClientID: testClientID, ClientSecret: testClientSecret, Auth: boshapi.AuthDiscover},
		"token URL":          {DirectorURL: server.URL, ClientID: testClientID, ClientSecret: testClientSecret, TokenURL: server.URL + "/oauth/token"},
		"access token":       {DirectorURL: server.URL, AccessToken: "token"},
		"basic":              {DirectorURL: server.URL, Username: "admin", Password: "password"},
	}

	for name, config := range configs {
		_, err := boshclient.New(context.Background(), config)
		require.NoError(t, err, name)
	}

	assert.Zero(t, hits.Load(), "New sends nothing to the director or UAA")
}

func TestNewNeverWritesToTheCallersConfig(t *testing.T) {
	t.Parallel()

	var info string

	server := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/info":
			writeString(t, writer, info)
		case "/oauth/token":
			writeString(t, writer, `{"access_token":"token","token_type":"bearer","expires_in":3600}`)
		default:
			writeString(t, writer, `[]`)
		}
	}))
	// The handler reads info, so it is set before the server starts.
	info = `{"user_authentication":{"type":"uaa","options":{"url":"http://` + server.Listener.Addr().String() + `"}}}`

	server.Start()
	defer server.Close()

	hostOnly := strings.TrimPrefix(server.URL, "http://")
	config := &boshapi.Config{DirectorURL: server.URL + "/", ClientID: testClientID, ClientSecret: testClientSecret}
	want := *config

	director, err := boshclient.New(context.Background(), config)
	require.NoError(t, err)

	_, err = director.Deployments().List(context.Background(), nil)
	require.NoError(t, err)
	assert.Equal(t, want, *config, "neither New nor discovery writes into the caller's Config")

	schemeless := &boshapi.Config{DirectorURL: hostOnly, AccessToken: "token"}

	_, err = boshclient.New(context.Background(), schemeless)
	require.NoError(t, err)
	assert.Equal(t, hostOnly, schemeless.DirectorURL, "the URL is normalized in a copy")
}

func TestFirstCallReportsAFailedDiscovery(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	director, err := boshclient.New(context.Background(), &boshapi.Config{
		DirectorURL:  server.URL,
		ClientID:     testClientID,
		ClientSecret: testClientSecret,
	})
	require.NoError(t, err)

	_, err = director.Deployments().List(context.Background(), nil)
	require.Error(t, err)

	var authErr *boshapi.AuthError
	require.ErrorAs(t, err, &authErr)
	assert.Equal(t, boshapi.AuthStageDiscovery, authErr.Stage)
	assert.Equal(t, server.URL, authErr.Director)
	assert.NotContains(t, err.Error(), "client-secret")
}

// restartingDirector answers GET /info with a UAA URL that points back at
// itself, issues a token at /oauth/token, and answers GET /deployments with
// 503 and Retry-After 0, counting those requests.
func restartingDirector(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()

	var hits atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/info":
			var info struct {
				Name               string `json:"name"`
				UserAuthentication struct {
					Type    string `json:"type"`
					Options struct {
						URL string `json:"url"`
					} `json:"options"`
				} `json:"user_authentication"`
			}

			info.Name = "director"
			info.UserAuthentication.Type = "uaa"
			info.UserAuthentication.Options.URL = "http://" + req.Host
			assert.NoError(t, json.NewEncoder(writer).Encode(info))
		case "/oauth/token":
			_, err := writer.Write([]byte(`{"access_token":"token","token_type":"bearer","expires_in":3600}`))
			assert.NoError(t, err)
		case "/deployments":
			hits.Add(1)
			writer.Header().Set("Retry-After", "0")
			writer.WriteHeader(http.StatusServiceUnavailable)
		default:
			writer.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)

	return server, &hits
}

func TestConvenienceConstructorsRetryThreeTimes(t *testing.T) {
	t.Parallel()

	constructors := map[string]func(context.Context, string) (boshapi.Client, error){
		"NewWithToken": func(ctx context.Context, directorURL string) (boshapi.Client, error) {
			return boshclient.NewWithToken(ctx, directorURL, "token")
		},
		"NewWithClientCredentials": func(ctx context.Context, directorURL string) (boshapi.Client, error) {
			return boshclient.NewWithClientCredentials(ctx, directorURL, "client-id", "client-secret")
		},
		"NewWithBasicAuth": func(ctx context.Context, directorURL string) (boshapi.Client, error) {
			return boshclient.NewWithBasicAuth(ctx, directorURL, "admin", "password")
		},
	}

	for name, build := range constructors {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server, hits := restartingDirector(t)

			director, err := build(context.Background(), server.URL)
			require.NoError(t, err)

			_, err = director.Deployments().List(context.Background(), nil)
			require.Error(t, err)
			assert.EqualValues(t, 4, hits.Load(), "one attempt and three retries")
		})
	}
}

// writeString writes value to writer, failing the test on error.
func writeString(tb testing.TB, writer http.ResponseWriter, value string) {
	tb.Helper()

	_, err := fmt.Fprint(writer, value)
	assert.NoError(tb, err)
}
