package http_test

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	boshhttp "github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const contextIDHeaderName = "X-Bosh-Context-Id"

func TestContextIDHeaderComesFromTheRequestContext(t *testing.T) {
	t.Parallel()

	var (
		mu   sync.Mutex
		seen []string
	)

	server, _ := countingServer(t, func(writer http.ResponseWriter, req *http.Request) {
		mu.Lock()
		seen = append(seen, req.Header.Get(contextIDHeaderName))
		mu.Unlock()

		writer.WriteHeader(http.StatusOK)
		writeString(t, writer, `{}`)
	})
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)
	ctx := boshapi.WithContextID(context.Background(), "ctx-123")

	_, err := client.Get(ctx, "/deployments", nil)
	require.NoError(t, err)

	_, err = client.PostYAML(ctx, "/deployments", "name: cf", nil)
	require.NoError(t, err)

	// The GET that starts a task goes through the client that never reuses
	// a connection, and it carries the ID as well.
	_, err = client.GetStartingTask(ctx, "/deployments/cf/vms", url.Values{"format": {"full"}})
	require.NoError(t, err)

	assert.Equal(t, []string{"ctx-123", "ctx-123", "ctx-123"}, seen)
}

func TestContextIDReachesEveryErrorTheRequestCanReturn(t *testing.T) {
	t.Parallel()

	ctx := boshapi.WithContextID(context.Background(), "ctx-err")

	t.Run("RedirectError", func(t *testing.T) {
		t.Parallel()

		server, _ := countingServer(t, redirectTo("/login"))
		defer server.Close()

		_, err := boshhttp.NewClient(server.URL, nil).PostYAML(ctx, "/deployments", "name: cf", nil)

		var redirectErr *boshapi.RedirectError
		require.ErrorAs(t, err, &redirectErr)
		assert.Equal(t, "ctx-err", redirectErr.ContextID)
		assert.Contains(t, err.Error(), "ctx-err")
	})

	t.Run("TaskAnswerError", func(t *testing.T) {
		t.Parallel()

		server, _ := countingServer(t, func(writer http.ResponseWriter, _ *http.Request) {
			writer.WriteHeader(http.StatusOK)
		})
		defer server.Close()

		resp, err := boshhttp.NewClient(server.URL, nil).PostYAML(ctx, "/deployments", "name: cf", nil)
		require.NoError(t, err)

		_, err = resp.RequireTask()

		var answerErr *boshapi.TaskAnswerError
		require.ErrorAs(t, err, &answerErr)
		assert.Equal(t, "ctx-err", answerErr.ContextID)
		assert.Contains(t, err.Error(), "ctx-err")
	})

	t.Run("TransportError", func(t *testing.T) {
		t.Parallel()

		server, _ := countingServer(t, func(writer http.ResponseWriter, _ *http.Request) {
			hijacker, ok := writer.(http.Hijacker)
			if !assert.True(t, ok) {
				return
			}

			conn, _, err := hijacker.Hijack()
			if assert.NoError(t, err) {
				assert.NoError(t, conn.Close())
			}
		})
		defer server.Close()

		_, err := boshhttp.NewClient(server.URL, nil).PostYAML(ctx, "/deployments", "name: cf", nil)

		var transportErr *boshapi.TransportError
		require.ErrorAs(t, err, &transportErr)
		assert.Equal(t, "ctx-err", transportErr.ContextID)
		assert.Contains(t, err.Error(), "ctx-err")
	})
}

func TestNoContextIDSendsNoHeader(t *testing.T) {
	t.Parallel()

	server, _ := countingServer(t, func(writer http.ResponseWriter, req *http.Request) {
		_, present := req.Header[http.CanonicalHeaderKey(contextIDHeaderName)]
		assert.False(t, present, "the request carries %s", contextIDHeaderName)

		writer.WriteHeader(http.StatusOK)
		writeString(t, writer, `{}`)
	})
	defer server.Close()

	_, err := boshhttp.NewClient(server.URL, nil).Get(context.Background(), "/deployments", nil)
	require.NoError(t, err)
}

func TestOverlongContextIDFailsBeforeSending(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writeString(t, writer, `{}`)
	})
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)

	// The director's own limit is 64 characters, so 64 goes through.
	_, err := client.Get(boshapi.WithContextID(context.Background(), strings.Repeat("a", 64)), "/deployments", nil)
	require.NoError(t, err)
	assert.EqualValues(t, 1, hits.Load())

	_, err = client.Get(boshapi.WithContextID(context.Background(), strings.Repeat("a", 65)), "/deployments", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "65 characters")
	assert.Contains(t, err.Error(), strconv.Quote(strings.Repeat("a", 65)))
	assert.Contains(t, err.Error(), "64")
	assert.Contains(t, err.Error(), "X-Bosh-Context-Id")
	assert.EqualValues(t, 1, hits.Load(), "the overlong request is never sent")
}

func TestContextIDWithAByteOutsidePrintableASCIIFailsBeforeSending(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writeString(t, writer, `{}`)
	})
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)

	for _, id := range []string{"a\r\nX-Evil: 1", "a\x00b", "a\x7fb", "caf\u00e9", "tab\tid"} {
		_, err := client.Get(boshapi.WithContextID(context.Background(), id), "/deployments", nil)
		require.Error(t, err, "ID %q", id)

		var transportErr *boshapi.TransportError
		assert.NotErrorAs(t, err, &transportErr, "ID %q is refused before the network is involved", id)
		assert.Contains(t, err.Error(), strconv.Quote(id), "ID %q", id)
		assert.Contains(t, err.Error(), "printable ASCII", "ID %q", id)
	}

	assert.EqualValues(t, 0, hits.Load(), "no request is sent")
}

func TestContextIDHeaderSurvivesA401Resend(t *testing.T) {
	t.Parallel()

	var (
		mu   sync.Mutex
		seen []string
	)

	server, _ := countingServer(t, func(writer http.ResponseWriter, req *http.Request) {
		mu.Lock()
		seen = append(seen, req.Header.Get(contextIDHeaderName))
		mu.Unlock()

		writer.WriteHeader(http.StatusUnauthorized)
	})
	defer server.Close()

	director := boshhttp.NewClient(server.URL, (&countingTokens{}).resolver())

	_, err := director.Get(boshapi.WithContextID(context.Background(), "ctx-401"), "/deployments", nil)
	require.Error(t, err)

	mu.Lock()
	defer mu.Unlock()

	assert.Equal(t, []string{"ctx-401", "ctx-401"}, seen, "the first request and its resend")
}

func TestContextIDHeaderIsOnEveryRetryAttempt(t *testing.T) {
	t.Parallel()

	var (
		mu   sync.Mutex
		seen []string
	)

	server, _ := countingServer(t, func(writer http.ResponseWriter, req *http.Request) {
		mu.Lock()
		seen = append(seen, req.Header.Get(contextIDHeaderName))
		mu.Unlock()

		writer.WriteHeader(http.StatusServiceUnavailable)
	})
	defer server.Close()

	_, err := fastRetries(server.URL).Get(boshapi.WithContextID(context.Background(), "ctx-503"), "/info", nil)
	require.Error(t, err)

	mu.Lock()
	defer mu.Unlock()

	require.Len(t, seen, retriesForTests+1)

	for attempt, id := range seen {
		assert.Equal(t, "ctx-503", id, "attempt %d", attempt+1)
	}
}
