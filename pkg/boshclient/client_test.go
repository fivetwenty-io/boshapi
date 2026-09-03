package boshclient_test

import (
	"context"
	"net/http"
	"net/http/httptest"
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
