package client_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	. "github.com/fivetwenty-io/boshapi/v1/internal/client"
	"github.com/fivetwenty-io/boshapi/v1/pkg/boshapi"
	"github.com/stretchr/testify/require"
)

// setupTestClient creates a test HTTP server and a client connected to it.
// The caller must close the server when done via the returned cleanup function.
func setupTestClient(t *testing.T, handler http.HandlerFunc) (*Client, func()) {
	t.Helper()
	server := httptest.NewServer(handler)
	c, err := New(context.Background(), &boshapi.Config{
		DirectorURL: server.URL,
		AccessToken: "test-token",
	})
	require.NoError(t, err)
	return c, server.Close
}
