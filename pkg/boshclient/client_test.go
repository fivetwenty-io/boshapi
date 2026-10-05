package boshclient_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/fivetwenty-io/boshapi/pkg/boshclient"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew_DirectorInfoRequestFails(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		writer.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	_, err := boshclient.New(context.Background(), &boshapi.Config{
		DirectorURL:  server.URL,
		ClientID:     "client-id",
		ClientSecret: "client-secret",
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, boshapi.ErrDirectorInfoRequest)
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
