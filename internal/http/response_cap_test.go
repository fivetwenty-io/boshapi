package http_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	boshhttp "github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const capTestLimit = 100

// bodyServer answers every request with status and a body of size bytes. A
// chunked answer has no Content-Length, so the client learns the size only by
// reading.
func bodyServer(t *testing.T, status, size int, chunked bool) (*httptest.Server, *atomic.Int32) {
	t.Helper()

	var hits atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		hits.Add(1)

		if !chunked {
			writer.Header().Set("Content-Length", strconv.Itoa(size))
		}

		writer.WriteHeader(status)

		body := []byte(strings.Repeat("x", size))
		for len(body) > 0 {
			count := min(len(body), 10)

			_, err := writer.Write(body[:count])
			if err != nil {
				return
			}

			if chunked {
				writer.(http.Flusher).Flush() //nolint:forcetypeassert // httptest's writer flushes
			}

			body = body[count:]
		}
	}))

	return server, &hits
}

func TestMaxResponseBytesAllowsABodyAtTheCap(t *testing.T) {
	t.Parallel()

	for _, chunked := range []bool{false, true} {
		server, _ := bodyServer(t, http.StatusOK, capTestLimit, chunked)

		client := boshhttp.NewClient(server.URL, nil, boshhttp.WithMaxResponseBytes(capTestLimit))

		resp, err := client.Get(context.Background(), "/p", nil)
		require.NoError(t, err)
		assert.Len(t, resp.Body, capTestLimit)

		server.Close()
	}
}

func TestMaxResponseBytesRefusesASuccessBodyOverTheCap(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		status  int
		size    int
		chunked bool
	}{
		"known length, one over, 200": {status: http.StatusOK, size: capTestLimit + 1},
		"known length, one over, 206": {status: http.StatusPartialContent, size: capTestLimit + 1},
		"known length, far over":      {status: http.StatusOK, size: 999},
		"unknown length, one over":    {status: http.StatusOK, size: capTestLimit + 1, chunked: true},
		"unknown length, 206":         {status: http.StatusPartialContent, size: capTestLimit + 1, chunked: true},
		"unknown length, far over":    {status: http.StatusOK, size: 999, chunked: true},
	}

	for name, test := range tests {
		wantLength := int64(test.size)
		if test.chunked {
			wantLength = -1
		}

		server, hits := bodyServer(t, test.status, test.size, test.chunked)

		client := boshhttp.NewClient(server.URL, nil,
			boshhttp.WithMaxResponseBytes(capTestLimit), boshhttp.WithRetryConfig(3, time.Millisecond, time.Millisecond))

		_, err := client.Get(context.Background(), "/tasks/1/output", nil)

		var tooLarge *boshapi.ResponseTooLargeError

		require.ErrorAs(t, err, &tooLarge, name)
		assert.Equal(t, http.MethodGet, tooLarge.Method, name)
		assert.Equal(t, "/tasks/1/output", tooLarge.Path, name)
		assert.Equal(t, test.status, tooLarge.Status, name)
		assert.Equal(t, int64(capTestLimit), tooLarge.Limit, name)
		assert.Equal(t, wantLength, tooLarge.ContentLength, name)
		assert.Contains(t, err.Error(), "MaxResponseBytes", name)
		assert.NotContains(t, err.Error(), "xxxx", name, "the error never repeats the body")
		assert.False(t, boshapi.IsOutcomeUnknown(err), name, "the director answered with a success")
		assert.Equal(t, int32(1), hits.Load(), name+": the request is never retried")

		server.Close()
	}
}

func TestMaxResponseBytesZeroMeansNoCap(t *testing.T) {
	t.Parallel()

	server, _ := bodyServer(t, http.StatusOK, 999, false)
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)

	resp, err := client.Get(context.Background(), "/p", nil)
	require.NoError(t, err)
	assert.Len(t, resp.Body, 999)
}

func TestMaxResponseBytesLeavesAnErrorAnswerAnAPIError(t *testing.T) {
	t.Parallel()

	for _, chunked := range []bool{false, true} {
		server, _ := bodyServer(t, http.StatusBadRequest, 999, chunked)

		client := boshhttp.NewClient(server.URL, nil, boshhttp.WithMaxResponseBytes(capTestLimit))

		_, err := client.Get(context.Background(), "/p", nil)

		var apiErr *boshapi.APIError

		require.ErrorAs(t, err, &apiErr)
		assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)

		var tooLarge *boshapi.ResponseTooLargeError

		assert.NotErrorAs(t, err, &tooLarge)

		server.Close()
	}
}

func TestMaxResponseBytesCapsAMutationAnswerWithoutHidingItsSuccess(t *testing.T) {
	t.Parallel()

	server, hits := bodyServer(t, http.StatusOK, 999, false)
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil, boshhttp.WithMaxResponseBytes(capTestLimit))

	_, err := client.Post(context.Background(), "/deployments", map[string]string{"a": "b"})

	var tooLarge *boshapi.ResponseTooLargeError

	require.ErrorAs(t, err, &tooLarge)
	assert.Equal(t, http.MethodPost, tooLarge.Method)
	assert.Contains(t, err.Error(), "request took effect")
	assert.Equal(t, int32(1), hits.Load())
}

func TestMaxResponseBytesCapsADownload(t *testing.T) {
	t.Parallel()

	t.Run("a body at the cap streams whole", func(t *testing.T) {
		t.Parallel()

		server, _ := bodyServer(t, http.StatusOK, capTestLimit, true)
		defer server.Close()

		client := boshhttp.NewClient(server.URL, nil, boshhttp.WithMaxResponseBytes(capTestLimit))

		body, err := client.GetStream(context.Background(), "/resources/abc", nil)
		require.NoError(t, err)

		defer func() { assert.NoError(t, body.Close()) }()

		data, err := io.ReadAll(body)
		require.NoError(t, err)
		assert.Len(t, data, capTestLimit)
	})

	t.Run("a known length over the cap fails before any byte is handed out", func(t *testing.T) {
		t.Parallel()

		server, _ := bodyServer(t, http.StatusOK, 999, false)
		defer server.Close()

		client := boshhttp.NewClient(server.URL, nil, boshhttp.WithMaxResponseBytes(capTestLimit))

		body, err := client.GetStream(context.Background(), "/resources/abc", nil)
		require.Nil(t, body)

		var tooLarge *boshapi.ResponseTooLargeError

		require.ErrorAs(t, err, &tooLarge)
		assert.Equal(t, int64(999), tooLarge.ContentLength)
	})

	t.Run("an unknown length hands out the cap and then fails", func(t *testing.T) {
		t.Parallel()

		server, _ := bodyServer(t, http.StatusOK, 999, true)
		defer server.Close()

		client := boshhttp.NewClient(server.URL, nil, boshhttp.WithMaxResponseBytes(capTestLimit))

		body, err := client.GetStream(context.Background(), "/resources/abc", nil)
		require.NoError(t, err)

		defer func() { assert.NoError(t, body.Close()) }()

		data, err := io.ReadAll(body)
		assert.Len(t, data, capTestLimit, "the caller got exactly the cap")

		var tooLarge *boshapi.ResponseTooLargeError

		require.ErrorAs(t, err, &tooLarge)
		assert.Equal(t, int64(-1), tooLarge.ContentLength)

		_, err = body.Read(make([]byte, 8))
		require.ErrorAs(t, err, &tooLarge, "the failure is kept for a later Read")
	})
}
