package http_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/iotest"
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

// blockingReader hands out head and then blocks until release is closed, as
// a pipe from a stalled download does.
type blockingReader struct {
	head    []byte
	release chan struct{}
}

func (b *blockingReader) Read(p []byte) (int, error) {
	if len(b.head) > 0 {
		n := copy(p, b.head)
		b.head = b.head[n:]

		return n, nil
	}

	<-b.release

	return 0, io.EOF
}

// TestPostStreamCancelsWithItsContext ends the context while the transport
// waits in a Read that only the test can release. The call must return with
// the context's error, not wait for the reader.
func TestPostStreamCancelsWithItsContext(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, func(_ http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)
	})

	stalled := &blockingReader{head: bytes.Repeat([]byte("t"), 4096), release: make(chan struct{})}
	t.Cleanup(func() { close(stalled.release) })

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	result := make(chan error, 1)

	go func() {
		_, err := boshhttp.NewClient(server.URL, nil).PostStream(ctx, "/releases", nil, tarballType, stalled, 1<<20)
		result <- err
	}()

	var err error

	select {
	case err = <-result:
	case <-time.After(5 * time.Second):
		t.Fatal("PostStream did not return after its context ended while the reader was blocked")
	}

	var transport *boshapi.TransportError

	require.ErrorAs(t, err, &transport)
	require.ErrorIs(t, transport.ContextErr, context.DeadlineExceeded)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.True(t, transport.Sent)
	assert.EqualValues(t, 1, hits.Load())
}

// producingReader hands out data for as long as it is read, and counts each
// Read made after the test marked the call as returned. calls is a plain
// field, so the race detector reports a Read that runs after PostStream
// returned without the return waiting for it.
type producingReader struct {
	calls    int
	returned atomic.Bool
	late     atomic.Int32
}

func (r *producingReader) Read(p []byte) (int, error) {
	r.calls++

	if r.returned.Load() {
		r.late.Add(1)
	}

	return len(p), nil
}

// TestPostStreamStopsReadingWhenTheDirectorAnswersEarly answers 413 after
// part of the body, as nginx does for a Content-Length above its limit, and
// goes on draining the body, as nginx does while it lingers on close. Once
// PostStream returns, nothing may read the caller's reader any more, because
// the caller may seek it back for a retry.
func TestPostStreamStopsReadingWhenTheDirectorAnswersEarly(t *testing.T) {
	t.Parallel()

	const readBeforeAnswer = 64 * 1024

	server, hits := countingServer(t, func(writer http.ResponseWriter, req *http.Request) {
		controller := http.NewResponseController(writer)
		assert.NoError(t, controller.EnableFullDuplex())

		_, err := io.ReadFull(req.Body, make([]byte, readBeforeAnswer))
		assert.NoError(t, err)

		writer.Header().Set("Content-Length", "0")
		writer.WriteHeader(http.StatusRequestEntityTooLarge)
		assert.NoError(t, controller.Flush())

		_, _ = io.Copy(io.Discard, req.Body)
	})

	source := &producingReader{}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	_, err := boshhttp.NewClient(server.URL, nil).PostStream(ctx, "/releases", nil, tarballType, source, 1<<40)
	source.returned.Store(true)
	callsAtReturn := source.calls

	var apiErr *boshapi.APIError

	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusRequestEntityTooLarge, apiErr.StatusCode)
	assert.EqualValues(t, 1, hits.Load())

	time.Sleep(200 * time.Millisecond)
	assert.Zero(t, source.late.Load(), "the reader was read after PostStream returned")
	assert.Equal(t, callsAtReturn, source.calls)
}

// refusingFirstDial returns a stream client whose first dial is refused, as
// when the director is restarting, and whose later dials connect. A mutation
// whose first dial fails may be retried, because the director never saw it,
// so only the stream's own no-retry rule keeps a second attempt from
// reading the caller's reader.
func refusingFirstDial() *http.Client {
	var (
		dials  atomic.Int32
		dialer net.Dialer
	)

	return &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if dials.Add(1) == 1 {
				return nil, &net.OpError{Op: "dial", Net: network, Err: syscall.ECONNREFUSED}
			}

			return dialer.DialContext(ctx, network, addr)
		},
	}}
}

// TestPostStreamIsNeverResent pins that a stream is sent at most once,
// whatever fails and however many retries the client allows. The cases that
// fail after the director saw the request also pin the rule that a mutation
// is never resent once it was sent. The refused first dial is the case only
// the stream's no-retry rule covers, and it leaves the reader untouched.
func TestPostStreamIsNeverResent(t *testing.T) {
	t.Parallel()

	payload := []byte(strings.Repeat("z", 4096))

	tests := map[string]struct {
		handler         func(http.ResponseWriter, *http.Request)
		refuseFirstDial bool
		wantHits        int32
		wantRead        int64
	}{
		"503 after the body": {
			handler: func(writer http.ResponseWriter, req *http.Request) {
				_, _ = io.Copy(io.Discard, req.Body)
				writer.WriteHeader(http.StatusServiceUnavailable)
			},
			wantHits: 1,
			wantRead: int64(len(payload)),
		},
		"429 after the body": {
			handler: func(writer http.ResponseWriter, req *http.Request) {
				_, _ = io.Copy(io.Discard, req.Body)
				writer.WriteHeader(http.StatusTooManyRequests)
			},
			wantHits: 1,
			wantRead: int64(len(payload)),
		},
		"connection dropped mid-body": {
			handler: func(writer http.ResponseWriter, req *http.Request) {
				_, _ = io.ReadFull(req.Body, make([]byte, 100))

				conn, _, err := writer.(http.Hijacker).Hijack() //nolint:forcetypeassert // httptest servers hijack
				if err == nil {
					_ = conn.Close()
				}
			},
			wantHits: 1,
			wantRead: -1,
		},
		"first dial refused": {
			handler:         answerWithTask,
			refuseFirstDial: true,
			wantHits:        0,
			wantRead:        0,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server, hits := countingServer(t, tt.handler)
			source := &countingReader{reader: bytes.NewReader(payload)}

			var opts []boshhttp.Option
			if tt.refuseFirstDial {
				opts = append(opts, boshhttp.WithClients(&boshhttp.Clients{Stream: refusingFirstDial()}))
			}

			_, err := fastRetries(server.URL, opts...).PostStream(context.Background(), "/stemcells", nil,
				tarballType, source, int64(len(payload)))
			require.Error(t, err)
			assert.Equal(t, tt.wantHits, hits.Load(), "the director saw the upload more than once")

			switch {
			case tt.wantRead == 0:
				assert.Zero(t, source.read.Load(), "the reader was read for a request that was never sent")
				assert.Zero(t, source.opens.Load(), "Read was called for a request that was never sent")
			case tt.wantRead > 0:
				assert.Equal(t, tt.wantRead, source.read.Load(), "the reader was not read exactly once")
				assert.Positive(t, source.opens.Load())
			default:
				assert.LessOrEqual(t, source.read.Load(), int64(len(payload)))
			}

			var transport *boshapi.TransportError
			if errors.As(err, &transport) {
				assert.Equal(t, 1, transport.Attempts)
			}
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
	assert.Zero(t, source.read.Load(), "the reader was read although nothing was sent")
	assert.Zero(t, source.opens.Load(), "Read was called although nothing was sent")
}

// TestPostStreamIsNotResentAfterA401 pins that a 401 to a stream replaces
// the token the director rejected but never resends the upload, so the
// caller's next upload carries a new token.
func TestPostStreamIsNotResentAfterA401(t *testing.T) {
	t.Parallel()

	var (
		lock    sync.Mutex
		bearers []string
	)

	server, hits := countingServer(t, func(writer http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)

		bearer := req.Header.Get("Authorization")

		lock.Lock()
		bearers = append(bearers, bearer)
		lock.Unlock()

		if bearer == "Bearer "+rejectedToken {
			writer.WriteHeader(http.StatusUnauthorized)

			return
		}

		answerWithTask(writer, req)
	})
	tokens := &rotatingTokens{current: rejectedToken, next: "gen-2"}
	director := boshhttp.NewClient(server.URL, auth.Fixed(auth.Credentials{Tokens: tokens}))
	source := &countingReader{reader: strings.NewReader("tarball")}

	_, err := director.PostStream(context.Background(), "/releases", nil, tarballType, source, int64(len("tarball")))
	require.Error(t, err)
	assert.True(t, boshapi.IsUnauthorized(err))
	require.ErrorContains(t, err, "the upload was not resent")
	assert.EqualValues(t, 1, hits.Load(), "the upload was resent")
	assert.EqualValues(t, len("tarball"), source.read.Load())
	assert.Equal(t, []string{rejectedToken}, tokens.seenStales(), "the rejected token was not replaced")

	resp, err := director.PostStream(context.Background(), "/releases", nil, tarballType,
		strings.NewReader("tarball"), int64(len("tarball")))
	require.NoError(t, err)
	require.NotNil(t, resp.Task)

	lock.Lock()
	defer lock.Unlock()

	assert.Equal(t, []string{"Bearer " + rejectedToken, "Bearer gen-2"}, bearers)
}

// TestPostStreamReportsAFailedRefreshAfterA401 keeps the 401 in the error
// when the token cannot be replaced, and still sends the upload once.
func TestPostStreamReportsAFailedRefreshAfterA401(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, func(writer http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)
		writer.WriteHeader(http.StatusUnauthorized)
	})
	tokens := &rotatingTokens{current: rejectedToken, err: errors.New("uaa is down")}
	director := boshhttp.NewClient(server.URL, auth.Fixed(auth.Credentials{Tokens: tokens}))

	_, err := director.PostStream(context.Background(), "/releases", nil, tarballType,
		strings.NewReader("tarball"), int64(len("tarball")))
	require.Error(t, err)
	assert.True(t, boshapi.IsUnauthorized(err))
	require.ErrorContains(t, err, "uaa is down")
	assert.EqualValues(t, 1, hits.Load())
	assert.Equal(t, []string{rejectedToken}, tokens.seenStales())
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

	server, hits := countingServer(t, func(writer http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)
		answerWithTask(writer, req)
	})

	_, err := boshhttp.NewClient(server.URL, nil).PostStream(context.Background(), "/releases", nil,
		tarballType, strings.NewReader("short"), 100)
	require.ErrorContains(t, err, "the reader ended after 5 of the 100 bytes")
	assert.LessOrEqual(t, hits.Load(), int32(1))
}

// TestPostStreamNamesACutShortUpload checks the error of an upload whose
// reader ends early, or fails, before size bytes. The director never gets a
// whole request, so the error must say the upload was cut short, not that
// the director may have accepted it, and it must wrap the cause.
func TestPostStreamNamesACutShortUpload(t *testing.T) {
	t.Parallel()

	errDisk := errors.New("disk read failed")

	cases := map[string]struct {
		reader io.Reader
		cause  error
	}{
		"reader ends early": {reader: strings.NewReader("short"), cause: io.ErrUnexpectedEOF},
		"reader fails": {
			reader: io.MultiReader(strings.NewReader("short"), iotest.ErrReader(errDisk)),
			cause:  errDisk,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server, _ := countingServer(t, func(writer http.ResponseWriter, req *http.Request) {
				_, _ = io.Copy(io.Discard, req.Body)
				answerWithTask(writer, req)
			})

			_, err := boshhttp.NewClient(server.URL, nil).PostStream(context.Background(), "/releases", nil,
				tarballType, tc.reader, 100)
			require.Error(t, err)
			require.ErrorIs(t, err, tc.cause)

			var transportErr *boshapi.TransportError
			require.ErrorAs(t, err, &transportErr)
			assert.NotContains(t, err.Error(), "may have accepted")
			assert.NotContains(t, err.Error(), "was sent")
			assert.Contains(t, err.Error(), "cut short")
			assert.Contains(t, err.Error(), "director cannot have accepted")
		})
	}
}

// TestPostStreamSendsOnlySizeBytesOfALongerReader gives a reader that holds
// far more than the size. Exactly size bytes go out and are read from the
// reader, and the director's 302 still names the task, because the director
// has a whole request of size bytes and starts a task on it.
func TestPostStreamSendsOnlySizeBytesOfALongerReader(t *testing.T) {
	t.Parallel()

	const size = 1024

	var received atomic.Int64

	server, hits := countingServer(t, func(writer http.ResponseWriter, req *http.Request) {
		n, err := io.Copy(io.Discard, req.Body)
		assert.NoError(t, err)
		received.Store(n)

		answerWithTask(writer, req)
	})

	source := &countingReader{reader: bytes.NewReader(make([]byte, 8<<20))}

	resp, err := boshhttp.NewClient(server.URL, nil).PostStream(context.Background(), "/releases", nil,
		tarballType, source, size)
	require.NoError(t, err)

	task, err := resp.RequireTask()
	require.NoError(t, err)
	assert.Equal(t, 42, task.ID)
	assert.EqualValues(t, 1, hits.Load())
	assert.EqualValues(t, size, received.Load(), "the director got more or less than size bytes")
	assert.EqualValues(t, size, source.read.Load(), "the reader was read past size")
}
