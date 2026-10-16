package client_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	. "github.com/fivetwenty-io/boshapi/internal/client"
	"github.com/fivetwenty-io/boshapi/internal/constants"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Fixture values shared across client tests, extracted to satisfy goconst.
const (
	testFieldName            = "name"
	testFieldVersion         = "version"
	testJobWeb               = "web"
	testConfigDefault        = "default"
	testConfigTypeCloud      = "cloud"
	testConfigTypeRuntime    = "runtime"
	testConfigContentValue   = "yaml"
	testConfigCreatedAt      = "2026-01-02 15:04:05 UTC"
	testVersion10            = "1.0"
	taskStateQueued          = constants.TaskStateQueued
	taskStateRecreate        = "recreate"
	taskStateDone            = "done"
	taskDescriptionCreate    = "create deployment"
	testTimestamp            = "2026-01-02T15:04:05Z"
	testDate                 = "2024-01-01"
	testInstanceUUID         = "instance-uuid-1"
	testDiskName             = "my-disk"
	testDiskPoolName         = "fast-disks"
	testUserAdmin            = "admin"
	eventActionCreate        = "create"
	testObjectTypeDeployment = "deployment"
	testAgentIDABC           = "abc"
	testIPAddress            = "10.0.0.1"
	testSnapshotUUID         = "snap-1"
	testDiskCID              = "cid-1"
	taskFieldState           = "state"
	taskFieldDescription     = "description"
	testManifestCF           = "---\nname: cf"
	deploymentQueryKey       = "deployment"
	testCommitHash           = "abc"
	nameQueryKey             = "name"
	versionQueryKey          = "version"
)

// setupTestClient creates a test HTTP server and a client connected to it.
// The caller must close the server when done via the returned cleanup function.
func setupTestClient(t *testing.T, handler http.HandlerFunc) (*Client, func()) {
	t.Helper()
	server := httptest.NewServer(handler)

	client, err := New(context.Background(), &boshapi.Config{
		DirectorURL: server.URL,
		AccessToken: "test-token",
	})
	require.NoError(t, err)

	return client, server.Close
}

// writeTaskRedirect answers the way the director answers every request that
// starts a task, with a 302 whose Location is the task.
func writeTaskRedirect(writer http.ResponseWriter, taskID int) {
	writeTaskRedirectWithStatus(writer, http.StatusFound, taskID)
}

// writeTaskRedirectWithStatus answers with status and a Location that is the
// task. A director answers a task-creating POST, PUT, or DELETE with a 303 over
// HTTP/1.1, and some proxies and older directors answer with a 302.
func writeTaskRedirectWithStatus(writer http.ResponseWriter, status, taskID int) {
	writer.Header().Set("Location", fmt.Sprintf("/tasks/%d", taskID))
	writer.WriteHeader(status)
}

// writeJSON encodes value as JSON to writer, failing the test on error.
func writeJSON(tb testing.TB, writer http.ResponseWriter, value any) {
	tb.Helper()
	assert.NoError(tb, json.NewEncoder(writer).Encode(value))
}

// writeString writes value to writer, failing the test on error.
func writeString(tb testing.TB, writer http.ResponseWriter, value string) {
	tb.Helper()

	_, err := fmt.Fprint(writer, value)
	assert.NoError(tb, err)
}

// setupRetryingTestClient is setupTestClient with retries switched on, so a
// test can show that a request is still sent once.
func setupRetryingTestClient(t *testing.T, handler http.HandlerFunc) (*Client, func()) {
	t.Helper()
	server := httptest.NewServer(handler)

	client, err := New(context.Background(), &boshapi.Config{
		DirectorURL:  server.URL,
		AccessToken:  "test-token",
		RetryMax:     3,
		RetryWaitMin: time.Millisecond,
		RetryWaitMax: time.Millisecond,
	})
	require.NoError(t, err)

	return client, server.Close
}

// countingReader counts the bytes read from it and the calls to Read.
type countingReader struct {
	reader io.Reader
	read   atomic.Int64
	calls  atomic.Int32
}

func (c *countingReader) Read(p []byte) (int, error) {
	c.calls.Add(1)

	n, err := c.reader.Read(p)
	c.read.Add(int64(n))

	return n, err //nolint:wrapcheck // a test reader passes the error through
}

// unreachableRetryingClient returns a client with retries switched on whose
// director URL nothing listens on, so every dial is refused.
func unreachableRetryingClient(t *testing.T) *Client {
	t.Helper()

	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	addr := listener.Addr().String()
	require.NoError(t, listener.Close())

	client, err := New(context.Background(), &boshapi.Config{
		DirectorURL:  "http://" + addr,
		AccessToken:  "test-token",
		RetryMax:     3,
		RetryWaitMin: time.Millisecond,
		RetryWaitMax: time.Millisecond,
	})
	require.NoError(t, err)

	return client
}

// assertUploadWasOneUnsentAttempt checks the error of an upload whose dial
// was refused. A refused dial is the one failure after which a plain
// mutation may be sent again, because the director never saw it, so only
// the rule for a streamed body holds the upload to one attempt, and the
// reader must not have been read.
func assertUploadWasOneUnsentAttempt(t *testing.T, err error, source *countingReader) {
	t.Helper()

	var transport *boshapi.TransportError

	require.ErrorAs(t, err, &transport)
	assert.Equal(t, 1, transport.Attempts, "the upload was retried")
	assert.False(t, transport.Sent)
	assert.Zero(t, source.read.Load(), "the reader was read although nothing was sent")
	assert.Zero(t, source.calls.Load(), "Read was called although nothing was sent")
}
