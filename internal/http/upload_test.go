package http_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fivetwenty-io/boshapi/internal/auth"
	boshhttp "github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const tarballType = "application/x-compressed"

// answerWithTask answers the way the director answers an upload, with a 302
// to the task.
func answerWithTask(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Location", "/tasks/42")
	writer.WriteHeader(http.StatusFound)
}

// countingReader counts how many bytes were read from it.
type countingReader struct {
	reader io.Reader
	read   atomic.Int64
	opens  atomic.Int32
}

func (c *countingReader) Read(p []byte) (int, error) {
	c.opens.Add(1)

	n, err := c.reader.Read(p)
	c.read.Add(int64(n))

	return n, err //nolint:wrapcheck // a test reader passes the error through
}

func TestPostStreamSendsTheTarballAsARawBody(t *testing.T) {
	t.Parallel()

	payload := bytes.Repeat([]byte("tarball"), 1000)

	var (
		got     []byte
		headers http.Header
		method  string
		query   string
		length  int64
	)

	server, _ := countingServer(t, func(writer http.ResponseWriter, req *http.Request) {
		headers, method, query, length = req.Header, req.Method, req.URL.RawQuery, req.ContentLength

		var err error

		got, err = io.ReadAll(req.Body)
		assert.NoError(t, err)

		answerWithTask(writer, req)
	})

	resp, err := boshhttp.NewClient(server.URL, nil).PostStream(context.Background(), "/releases",
		map[string][]string{"fix": {"true"}}, tarballType, bytes.NewReader(payload), int64(len(payload)))
	require.NoError(t, err)

	task, err := resp.RequireTask()
	require.NoError(t, err)
	assert.Equal(t, 42, task.ID)

	assert.Equal(t, http.MethodPost, method)
	assert.Equal(t, "fix=true", query)
	assert.Equal(t, tarballType, headers.Get("Content-Type"))
	assert.EqualValues(t, len(payload), length)
	assert.Empty(t, headers.Get("Transfer-Encoding"))
	assert.Equal(t, payload, got)
}

// TestPostStreamDoesNotBufferTheBody holds the second half of the body back
// until the server has read the first half. A client that read the whole
// body before it sent anything would wait for the release forever.
func TestPostStreamDoesNotBufferTheBody(t *testing.T) {
	t.Parallel()

	const half = 256 * 1024

	serverGotFirstHalf := make(chan struct{})
	first := bytes.Repeat([]byte("a"), half)
	second := bytes.Repeat([]byte("b"), half)

	reader := io.MultiReader(bytes.NewReader(first), readerFunc(func(p []byte) (int, error) {
		select {
		case <-serverGotFirstHalf:
			return copy(p, second[:1]), io.EOF
		case <-time.After(10 * time.Second):
			return 0, io.ErrNoProgress
		}
	}))

	server, _ := countingServer(t, func(writer http.ResponseWriter, req *http.Request) {
		_, err := io.ReadFull(req.Body, make([]byte, half))
		assert.NoError(t, err)
		close(serverGotFirstHalf)

		_, err = io.Copy(io.Discard, req.Body)
		assert.NoError(t, err)

		answerWithTask(writer, req)
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	resp, err := boshhttp.NewClient(server.URL, nil).PostStream(ctx, "/stemcells", nil, tarballType, reader, half+1)
	require.NoError(t, err)
	require.NotNil(t, resp.Task)
}

type readerFunc func(p []byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

// TestPostStreamIsNotCutOffByTheHTTPTimeout sends a body that takes four
// times as long as HTTPTimeout to write.
func TestPostStreamIsNotCutOffByTheHTTPTimeout(t *testing.T) {
	t.Parallel()

	clients, err := boshhttp.NewClients(&boshapi.Config{HTTPTimeout: 150 * time.Millisecond})
	require.NoError(t, err)

	const chunks = 8

	var sent int

	slow := readerFunc(func(p []byte) (int, error) {
		if sent == chunks {
			return 0, io.EOF
		}

		time.Sleep(75 * time.Millisecond)

		sent++

		return copy(p, "x"), nil
	})

	server, _ := countingServer(t, func(writer http.ResponseWriter, req *http.Request) {
		_, err := io.Copy(io.Discard, req.Body)
		assert.NoError(t, err)

		answerWithTask(writer, req)
	})

	resp, err := boshhttp.NewClient(server.URL, nil, boshhttp.WithClients(clients)).
		PostStream(context.Background(), "/releases", nil, tarballType, slow, chunks)
	require.NoError(t, err)
	require.NotNil(t, resp.Task)
}

func TestPostStreamCancelsWithItsContext(t *testing.T) {
	t.Parallel()

	server, _ := countingServer(t, func(_ http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)
	})

	ctx, cancel := context.WithCancel(context.Background())
	stalled := readerFunc(func([]byte) (int, error) {
		cancel()
		<-ctx.Done()

		return 0, ctx.Err()
	})

	_, err := boshhttp.NewClient(server.URL, nil).PostStream(ctx, "/releases", nil, tarballType, stalled, 10)
	require.Error(t, err)
}

// TestPostStreamIsNeverResent pins that a stream is sent at most once,
// whatever fails and however many retries the client allows.
func TestPostStreamIsNeverResent(t *testing.T) {
	t.Parallel()

	payload := []byte(strings.Repeat("z", 4096))

	tests := map[string]func(http.ResponseWriter, *http.Request){
		"503 after the body": func(writer http.ResponseWriter, req *http.Request) {
			_, _ = io.Copy(io.Discard, req.Body)
			writer.WriteHeader(http.StatusServiceUnavailable)
		},
		"429 after the body": func(writer http.ResponseWriter, req *http.Request) {
			_, _ = io.Copy(io.Discard, req.Body)
			writer.WriteHeader(http.StatusTooManyRequests)
		},
		"connection dropped mid-body": func(writer http.ResponseWriter, req *http.Request) {
			_, _ = io.ReadFull(req.Body, make([]byte, 100))

			conn, _, err := writer.(http.Hijacker).Hijack() //nolint:forcetypeassert // httptest servers hijack
			if err == nil {
				_ = conn.Close()
			}
		},
	}

	for name, handler := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server, hits := countingServer(t, handler)
			source := &countingReader{reader: bytes.NewReader(payload)}

			_, err := fastRetries(server.URL).PostStream(context.Background(), "/stemcells", nil,
				tarballType, source, int64(len(payload)))
			require.Error(t, err)
			assert.EqualValues(t, 1, hits.Load(), "the director saw the upload more than once")
		})
	}
}

// TestPostStreamIsNotRetriedAfterADialFailure holds the stream to one
// attempt even where a plain mutation may be resent, because the reader
// cannot be rewound for a caller who wants to know it was untouched.
func TestPostStreamIsNotRetriedAfterADialFailure(t *testing.T) {
	t.Parallel()

	source := &countingReader{reader: strings.NewReader("tarball")}

	_, err := fastRetries("http://"+closedAddress(t)).PostStream(context.Background(), "/releases", nil,
		tarballType, source, int64(len("tarball")))
	require.Error(t, err)

	var transport *boshapi.TransportError

	require.ErrorAs(t, err, &transport)
	assert.Equal(t, 1, transport.Attempts)
	assert.False(t, transport.Sent)
	assert.True(t, transport.Mutation)
}

// TestPostStreamIsNotResentAfterA401 pins that the 401 refresh, which resends
// other requests, stays out of a stream that has already been read.
func TestPostStreamIsNotResentAfterA401(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, func(writer http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)
		writer.WriteHeader(http.StatusUnauthorized)
	})
	tokens := &rotatingTokens{current: rejectedToken, next: "gen-2"}
	director := boshhttp.NewClient(server.URL, auth.Fixed(auth.Credentials{Tokens: tokens}))

	_, err := director.PostStream(context.Background(), "/releases", nil, tarballType,
		strings.NewReader("tarball"), int64(len("tarball")))
	require.Error(t, err)
	assert.True(t, boshapi.IsUnauthorized(err))
	assert.EqualValues(t, 1, hits.Load())
	assert.Empty(t, tokens.seenStales(), "no token was refreshed for a request that cannot be resent")
}

func TestPostStreamRefusesABodyItCannotSend(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		body io.Reader
		size int64
	}{
		"no reader":     {body: nil, size: 10},
		"zero size":     {body: strings.NewReader("x"), size: 0},
		"negative size": {body: strings.NewReader("x"), size: -1},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server, hits := countingServer(t, answerWithTask)

			_, err := boshhttp.NewClient(server.URL, nil).PostStream(context.Background(), "/releases", nil,
				tarballType, tt.body, tt.size)
			require.Error(t, err)
			assert.Zero(t, hits.Load(), "nothing should have been sent")
		})
	}
}

func TestPostStreamFailsWhenTheReaderIsShorterThanTheSize(t *testing.T) {
	t.Parallel()

	server, _ := countingServer(t, func(writer http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)
		answerWithTask(writer, req)
	})

	_, err := boshhttp.NewClient(server.URL, nil).PostStream(context.Background(), "/releases", nil,
		tarballType, strings.NewReader("short"), 100)
	require.Error(t, err)
}
