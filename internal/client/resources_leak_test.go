package client_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	// leakSettleLimit bounds every wait for a connection or a goroutine to
	// go away. It is far longer than any step takes, so a loaded machine
	// never trips it, and it only turns a leak into a failure.
	leakSettleLimit = 15 * time.Second
	// leakPollEvery is how often a settle loop looks again.
	leakPollEvery = 10 * time.Millisecond
	// leakGoroutineSlack allows for a runtime goroutine that starts between
	// the baseline and the check. A leaked connection holds at least two
	// goroutines on the client side, so the slack cannot hide one.
	leakGoroutineSlack = 1
	// bigBody is larger than the response a download buffers on its own, so
	// an early close leaves unread bytes behind.
	bigBody = 8 << 20
	// bigErrorBody is larger than the 64 KiB of an error answer the client
	// reads, so closing it leaves unread bytes behind.
	bigErrorBody = 256 << 10
)

// connTracker follows the server side of every connection a test opens.
type connTracker struct {
	mutex  sync.Mutex
	states map[net.Conn]http.ConnState
}

func (c *connTracker) track(conn net.Conn, state http.ConnState) {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	if c.states == nil {
		c.states = map[net.Conn]http.ConnState{}
	}

	c.states[conn] = state
}

// inUse counts the connections that are neither closed nor parked idle in
// the client's pool, which is where a leaked body or request keeps one.
func (c *connTracker) inUse() int {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	count := 0

	for _, state := range c.states {
		if state != http.StateClosed && state != http.StateIdle && state != http.StateHijacked {
			count++
		}
	}

	return count
}

func (c *connTracker) opened() int {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	return len(c.states)
}

// settledGoroutines waits for the goroutine count to stop changing, and
// returns it. Earlier tests may still be winding down.
func settledGoroutines(t *testing.T) int {
	t.Helper()

	last := -1
	stable := 0
	deadline := time.Now().Add(leakSettleLimit)

	for time.Now().Before(deadline) {
		runtime.GC()

		count := runtime.NumGoroutine()
		if count == last {
			stable++
			if stable >= 5 {
				return count
			}
		} else {
			last, stable = count, 0
		}

		time.Sleep(leakPollEvery)
	}

	return runtime.NumGoroutine()
}

// leakServer starts a server for handler whose connections a tracker sees,
// and returns a check that the test calls last. The check closes the server,
// which also closes the client's side of every connection, then waits for
// the goroutines to come back to where they were before the server started.
func leakServer(t *testing.T, handler http.HandlerFunc) (*httptest.Server, *connTracker, func()) {
	t.Helper()

	baseline := settledGoroutines(t)
	tracker := &connTracker{}

	server := httptest.NewUnstartedServer(handler)
	server.Config.ConnState = tracker.track
	server.Start()

	var closeOnce sync.Once

	// A leak can leave a handler blocked on a client that never reads. Closing
	// the connections first lets the server shut down, so a leak fails the
	// test instead of hanging it.
	closeServer := func() {
		closeOnce.Do(func() {
			server.CloseClientConnections()
			server.Close()
		})
	}
	t.Cleanup(closeServer)

	check := func() {
		t.Helper()

		closeServer()

		assert.Eventually(t, func() bool {
			runtime.GC()

			return runtime.NumGoroutine() <= baseline+leakGoroutineSlack
		}, leakSettleLimit, leakPollEvery, "goroutines were left running: baseline %d, now %d",
			baseline, runtime.NumGoroutine())
	}

	return server, tracker, check
}

// requireNoConnectionInUse waits for every connection to be closed or idle.
func requireNoConnectionInUse(t *testing.T, tracker *connTracker) {
	t.Helper()

	require.Eventually(t, func() bool { return tracker.inUse() == 0 }, leakSettleLimit, leakPollEvery,
		"%d connection(s) are still in use", tracker.inUse())
}

// The leak tests count goroutines for the whole process, so none of them runs
// in parallel with another test.

//nolint:paralleltest // it counts goroutines for the whole process
func TestDownloadLeaksNothingAfterACancel(t *testing.T) {
	release := make(chan struct{})

	server, tracker, check := leakServer(t, func(writer http.ResponseWriter, req *http.Request) {
		_, err := writer.Write([]byte("first chunk"))
		assert.NoError(t, err)

		if flusher, ok := writer.(http.Flusher); assert.True(t, ok) {
			flusher.Flush()
		}

		select {
		case <-req.Context().Done():
		case <-release:
		}
	})
	t.Cleanup(func() { close(release) })

	client := downloadClient(t, server, boshapi.Config{})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	body, err := client.Resources().Download(ctx, blobstoreID)
	require.NoError(t, err)

	first := make([]byte, len("first chunk"))
	_, err = body.Read(first)
	require.NoError(t, err)

	cancel()

	_, err = readAllWithin(t, body)
	require.ErrorIs(t, err, context.Canceled)
	require.NoError(t, body.Close())

	requireNoConnectionInUse(t, tracker)
	assert.Positive(t, tracker.opened())
	check()
}

//nolint:paralleltest // it counts goroutines for the whole process
func TestDownloadLeaksNothingAfterAnEarlyClose(t *testing.T) {
	server, tracker, check := leakServer(t, func(writer http.ResponseWriter, req *http.Request) {
		chunk := []byte(strings.Repeat("z", 64<<10))

		for sent := 0; sent < bigBody; sent += len(chunk) {
			_, err := writer.Write(chunk)
			if err != nil || req.Context().Err() != nil {
				return
			}
		}
	})

	client := downloadClient(t, server, boshapi.Config{})

	body, err := client.Resources().Download(context.Background(), blobstoreID)
	require.NoError(t, err)

	head := make([]byte, 16)
	_, err = body.Read(head)
	require.NoError(t, err)

	require.NoError(t, body.Close())

	requireNoConnectionInUse(t, tracker)
	assert.Positive(t, tracker.opened())
	check()
}

//nolint:paralleltest // it counts goroutines for the whole process
func TestDownloadLeaksNothingAfterAnErrorAnswer(t *testing.T) {
	answers := map[string]struct {
		status int
		body   string
	}{
		"a small JSON error":     {status: http.StatusNotFound, body: `{"code":10000,"description":"no such blob"}`},
		"a large error body":     {status: http.StatusInternalServerError, body: strings.Repeat("e", bigErrorBody)},
		"an empty 403 body":      {status: http.StatusForbidden, body: ""},
		"a redirect to nowhere":  {status: http.StatusFound, body: ""},
		"a bad gateway page":     {status: http.StatusBadGateway, body: "<html>bad gateway</html>"},
		"a service unavailable":  {status: http.StatusServiceUnavailable, body: strings.Repeat("u", bigErrorBody)},
		"an unauthorized answer": {status: http.StatusUnauthorized, body: "no"},
	}

	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			server, tracker, check := leakServer(t, func(writer http.ResponseWriter, _ *http.Request) {
				if answer.status == http.StatusFound {
					writer.Header().Set("Location", "/elsewhere")
				}

				writer.WriteHeader(answer.status)
				_, _ = writer.Write([]byte(answer.body))
			})

			client := downloadClient(t, server, boshapi.Config{})

			body, err := client.Resources().Download(context.Background(), blobstoreID)
			require.Error(t, err)
			assert.Nil(t, body, "a failed download returns no body")

			requireNoConnectionInUse(t, tracker)
			assert.Positive(t, tracker.opened())
			check()
		})
	}
}
