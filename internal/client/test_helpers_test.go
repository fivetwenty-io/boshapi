package client_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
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
	writer.Header().Set("Location", fmt.Sprintf("/tasks/%d", taskID))
	writer.WriteHeader(http.StatusFound)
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
