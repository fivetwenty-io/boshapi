package http_test

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fivetwenty-io/boshapi/internal/client"
	boshhttp "github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/fivetwenty-io/boshapi/pkg/boshclient"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const hungRequestLimit = 2 * time.Second

func infoHandler(t *testing.T) http.Handler {
	t.Helper()

	return http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writeString(t, writer, `{"name":"private-ca-director","uuid":"abc","user_authentication":{"type":"uaa","options":{"url":"https://uaa.example.com:8443"}}}`)
	})
}

func serverCAPEM(t *testing.T, server *httptest.Server) string {
	t.Helper()

	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
}

func TestPrivateCATrustsTheDirector(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(infoHandler(t))
	defer server.Close()

	trusted, err := client.New(context.Background(), &boshapi.Config{
		DirectorURL: server.URL,
		CACert:      serverCAPEM(t, server),
	})
	require.NoError(t, err)

	info, err := trusted.GetInfo(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "private-ca-director", info.Name)

	untrusted, err := client.New(context.Background(), &boshapi.Config{
		DirectorURL:  server.URL,
		RetryMax:     1,
		RetryWaitMin: time.Millisecond,
		RetryWaitMax: time.Millisecond,
	})
	require.NoError(t, err)

	_, err = untrusted.GetInfo(context.Background())
	require.Error(t, err)

	var unknownAuthority x509.UnknownAuthorityError
	assert.ErrorAs(t, err, &unknownAuthority)
}

func TestCACertAcceptsAFilePath(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(infoHandler(t))
	defer server.Close()

	caPath := filepath.Join(t.TempDir(), "ca.pem")
	require.NoError(t, os.WriteFile(caPath, []byte(serverCAPEM(t, server)), 0o600))

	director, err := client.New(context.Background(), &boshapi.Config{DirectorURL: server.URL, CACert: caPath})
	require.NoError(t, err)

	info, err := director.GetInfo(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "private-ca-director", info.Name)
}

func TestSkipTLSVerifyTrustsAnyCertificate(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(infoHandler(t))
	defer server.Close()

	director, err := client.New(context.Background(), &boshapi.Config{DirectorURL: server.URL, SkipTLSVerify: true})
	require.NoError(t, err)

	info, err := director.GetInfo(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "private-ca-director", info.Name)
}

func TestHTTPTimeoutEndsAHungRequest(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		<-release
	}))

	defer server.Close()
	defer close(release)

	director, err := client.New(context.Background(), &boshapi.Config{
		DirectorURL:  server.URL,
		HTTPTimeout:  200 * time.Millisecond,
		RetryMax:     1,
		RetryWaitMin: time.Millisecond,
		RetryWaitMax: time.Millisecond,
	})
	require.NoError(t, err)

	start := time.Now()
	_, err = director.GetInfo(context.Background())

	require.Error(t, err)
	assert.Less(t, time.Since(start), hungRequestLimit)

	var netErr net.Error

	require.ErrorAs(t, err, &netErr)
	assert.True(t, netErr.Timeout(), "expected a timeout error, got %v", err)
}

func TestStreamClientHasNoWholeRequestTimeout(t *testing.T) {
	t.Parallel()

	clients, err := boshhttp.NewClients(&boshapi.Config{DirectorURL: "https://bosh.example.com", HTTPTimeout: 200 * time.Millisecond})
	require.NoError(t, err)

	assert.Equal(t, 200*time.Millisecond, clients.JSON.Timeout)
	assert.Zero(t, clients.Stream.Timeout)
	assert.Same(t, clients.JSON.Transport, clients.Stream.Transport)
	assert.NotNil(t, clients.JSON.CheckRedirect)
}

func TestHTTPTimeoutDefaultsToSixtySeconds(t *testing.T) {
	t.Parallel()

	clients, err := boshhttp.NewClients(&boshapi.Config{DirectorURL: "https://bosh.example.com"})
	require.NoError(t, err)

	assert.Equal(t, 60*time.Second, clients.JSON.Timeout)
}

// directorWithUAA answers GET /info naming a UAA on the same server, a token
// request with a token, and GET /deployments only when it carries that token.
func directorWithUAA(t *testing.T) http.Handler {
	t.Helper()

	return http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		writer.Header().Set("Content-Type", "application/json")

		switch req.URL.Path {
		case "/oauth/token":
			writeString(t, writer, `{"access_token":"tok","token_type":"bearer","expires_in":3600}`)
		case "/info":
			writeString(t, writer, `{"name":"shared","user_authentication":{"type":"uaa","options":{"url":"`+
				"https://"+req.Host+`"}}}`)
		default:
			if req.Header.Get("Authorization") != "Bearer tok" {
				writer.WriteHeader(http.StatusUnauthorized)

				return
			}

			writeString(t, writer, `[]`)
		}
	})
}

func TestDiscoveryTrustsThePrivateCA(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(directorWithUAA(t))
	defer server.Close()

	trusted, err := boshclient.New(context.Background(), &boshapi.Config{
		DirectorURL:  server.URL,
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		CACert:       serverCAPEM(t, server),
	})
	require.NoError(t, err)

	_, err = trusted.Deployments().List(context.Background(), nil)
	require.NoError(t, err)

	untrusted, err := boshclient.New(context.Background(), &boshapi.Config{
		DirectorURL:  server.URL,
		ClientID:     "client-id",
		ClientSecret: "client-secret",
	})
	require.NoError(t, err)

	_, err = untrusted.Deployments().List(context.Background(), nil)

	var authErr *boshapi.AuthError

	require.ErrorAs(t, err, &authErr)
	assert.Equal(t, boshapi.AuthStageDiscovery, authErr.Stage)

	var unknownAuthority x509.UnknownAuthorityError

	assert.ErrorAs(t, err, &unknownAuthority)
}

func TestInvalidCACertFailsConstruction(t *testing.T) {
	t.Parallel()

	missing := filepath.Join(t.TempDir(), "missing.pem")

	tests := map[string]struct {
		caCert string
		want   string
	}{
		"unreadable path":  {caCert: missing, want: missing},
		"pem with no cert": {caCert: "-----BEGIN GARBAGE-----\nnot a cert\n-----END GARBAGE-----\n", want: "no certificates"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			config := &boshapi.Config{DirectorURL: "https://bosh.example.com", CACert: test.caCert}

			_, err := client.New(context.Background(), config)
			require.ErrorIs(t, err, boshapi.ErrInvalidCACert)
			assert.Contains(t, err.Error(), test.want)

			_, err = boshclient.New(context.Background(), config)
			require.ErrorIs(t, err, boshapi.ErrInvalidCACert)
		})
	}
}

func TestDiscoveryAndDirectorShareOneTransport(t *testing.T) {
	t.Parallel()

	var connections atomic.Int32

	server := httptest.NewUnstartedServer(nil)
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			connections.Add(1)
		}
	}
	server.Config.Handler = directorWithUAA(t)
	server.StartTLS()

	defer server.Close()

	director, err := boshclient.New(context.Background(), &boshapi.Config{
		DirectorURL:  server.URL,
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		CACert:       serverCAPEM(t, server),
	})
	require.NoError(t, err)

	info, err := director.GetInfo(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "shared", info.Name)

	_, err = director.Deployments().List(context.Background(), nil)
	require.NoError(t, err)

	// GetInfo, discovery, the token request, and the director request reuse one
	// connection only when they go through the same transport.
	assert.EqualValues(t, 1, connections.Load())
}
