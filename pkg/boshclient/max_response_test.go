package boshclient_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/fivetwenty-io/boshapi/pkg/boshclient"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const maxBytesTestLimit = 64

func TestMaxResponseBytesCapsEveryResourceCall(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/tasks/7/output" {
			writeString(t, writer, strings.Repeat("log line\n", 20))

			return
		}

		writeString(t, writer, `{"id":7,"state":"done"}`)
	}))
	defer server.Close()

	director, err := boshclient.New(context.Background(), &boshapi.Config{
		DirectorURL:      server.URL,
		AccessToken:      httpClientTestToken,
		MaxResponseBytes: maxBytesTestLimit,
	})
	require.NoError(t, err)

	task, err := director.Tasks().Get(context.Background(), 7)
	require.NoError(t, err, "a small answer passes")
	assert.Equal(t, 7, task.ID)

	_, err = director.Tasks().GetOutput(context.Background(), 7, nil)

	var tooLarge *boshapi.ResponseTooLargeError

	require.ErrorAs(t, err, &tooLarge)
	assert.Equal(t, int64(maxBytesTestLimit), tooLarge.Limit)
	assert.Equal(t, "/tasks/7/output", tooLarge.Path)
}

func TestMaxResponseBytesCapsTheDiscoveryRead(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writeString(t, writer, `{"name":"`+strings.Repeat("d", 200)+`"}`)
	}))
	defer server.Close()

	director, err := boshclient.New(context.Background(), &boshapi.Config{
		DirectorURL:      server.URL,
		ClientID:         testClientID,
		ClientSecret:     testClientSecret,
		Auth:             boshapi.AuthDiscover,
		MaxResponseBytes: maxBytesTestLimit,
	})
	require.NoError(t, err)

	_, err = director.Tasks().Get(context.Background(), 7)

	var tooLarge *boshapi.ResponseTooLargeError

	require.ErrorAs(t, err, &tooLarge)
	assert.Equal(t, "/info", tooLarge.Path)
	assert.NotContains(t, err.Error(), testClientSecret)
}

func TestMaxResponseBytesWorksWithACallersHTTPClient(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writeString(t, writer, strings.Repeat("x", 500))
	}))
	defer server.Close()

	director, err := boshclient.New(context.Background(), &boshapi.Config{
		DirectorURL:      server.URL,
		AccessToken:      httpClientTestToken,
		HTTPClient:       &http.Client{},
		MaxResponseBytes: maxBytesTestLimit,
	})
	require.NoError(t, err)

	_, err = director.Tasks().GetOutput(context.Background(), 7, nil)

	var tooLarge *boshapi.ResponseTooLargeError

	require.ErrorAs(t, err, &tooLarge)
}

func TestMaxResponseBytesRefusesANegativeCap(t *testing.T) {
	t.Parallel()

	_, err := boshclient.New(context.Background(), &boshapi.Config{
		DirectorURL:      "https://director.example.com:25555",
		AccessToken:      httpClientTestToken,
		MaxResponseBytes: -1,
	})
	require.ErrorIs(t, err, boshapi.ErrInvalidHTTPConfig)
	assert.Contains(t, err.Error(), "MaxResponseBytes")
}
