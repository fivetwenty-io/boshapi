package client_test

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"

	. "github.com/fivetwenty-io/boshapi/internal/client"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// redirectOnly answers path with a 302 to location and fails the test when
// anything else is requested, such as a follow-up GET for the task. The
// returned counter holds the number of requests the server received.
func redirectOnly(t *testing.T, path, location string) (http.HandlerFunc, *atomic.Int32) {
	t.Helper()

	var hits atomic.Int32

	return func(writer http.ResponseWriter, req *http.Request) {
		hits.Add(1)

		if req.URL.Path != path {
			t.Errorf("unexpected request %s %s: the task ID comes from Location", req.Method, req.URL.Path)
			writer.WriteHeader(http.StatusInternalServerError)

			return
		}

		writer.Header().Set("Location", location)
		writer.WriteHeader(http.StatusFound)
	}, &hits
}

func TestDeployReturnsTheTaskFromTheRedirect(t *testing.T) {
	t.Parallel()

	handler, hits := redirectOnly(t, "/deployments", "https://director.internal:25555/tasks/42")

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	task, err := client.Deployments().Deploy(context.Background(), "name: cf", nil)
	require.NoError(t, err)

	assert.Equal(t, 42, task.ID)
	assert.Equal(t, "queued", task.State)
	assert.EqualValues(t, 1, hits.Load())
}

func TestRelativeLocationIsAcceptedByDelete(t *testing.T) {
	t.Parallel()

	handler, hits := redirectOnly(t, "/deployments/cf", "/tasks/43")

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	task, err := client.Deployments().Delete(context.Background(), "cf", nil)
	require.NoError(t, err)

	assert.Equal(t, 43, task.ID)
	assert.EqualValues(t, 1, hits.Load())
}

func TestListDetailedReturnsTheRedirectTask(t *testing.T) {
	t.Parallel()

	handler, hits := redirectOnly(t, "/deployments/cf/vms", "/tasks/44")

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	task, err := client.VMs().ListDetailed(context.Background(), "cf")
	require.NoError(t, err)
	assert.Equal(t, 44, task.ID)
	assert.EqualValues(t, 1, hits.Load())

	handler, hits = redirectOnly(t, "/deployments/cf/instances", "/tasks/45")

	instances, cleanupInstances := setupTestClient(t, handler)
	defer cleanupInstances()

	task, err = instances.Instances().ListDetailed(context.Background(), "cf")
	require.NoError(t, err)
	assert.Equal(t, 45, task.ID)
	assert.EqualValues(t, 1, hits.Load())
}

func TestFetchLogsReturnsTheRedirectTask(t *testing.T) {
	t.Parallel()

	handler, hits := redirectOnly(t, "/deployments/cf/jobs/web/0/logs", "/tasks/46")

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	task, err := client.Instances().FetchLogs(context.Background(), "cf", "web", "0", nil)
	require.NoError(t, err)

	assert.Equal(t, 46, task.ID)
	assert.EqualValues(t, 1, hits.Load())
}

func TestRedirectWithoutATaskIDReachesTheCaller(t *testing.T) {
	t.Parallel()

	calls := map[string]struct {
		path string
		call func(client *Client) error
	}{
		"Deploy": {"/deployments", func(client *Client) error {
			_, err := client.Deployments().Deploy(context.Background(), "name: cf", nil)

			return err
		}},
		"VMs ListDetailed": {"/deployments/cf/vms", func(client *Client) error {
			_, err := client.VMs().ListDetailed(context.Background(), "cf")

			return err
		}},
		"Instances ListDetailed": {"/deployments/cf/instances", func(client *Client) error {
			_, err := client.Instances().ListDetailed(context.Background(), "cf")

			return err
		}},
		"FetchLogs": {"/deployments/cf/jobs/web/0/logs", func(client *Client) error {
			_, err := client.Instances().FetchLogs(context.Background(), "cf", "web", "0", nil)

			return err
		}},
	}

	for name, tc := range calls {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handler, hits := redirectOnly(t, tc.path, "/login")

			client, cleanup := setupTestClient(t, handler)
			defer cleanup()

			err := tc.call(client)
			require.Error(t, err)

			var redirectErr *boshapi.RedirectError
			require.ErrorAs(t, err, &redirectErr)
			assert.Equal(t, "/login", redirectErr.Location)
			assert.True(t, boshapi.IsOutcomeUnknown(err))
			assert.EqualValues(t, 1, hits.Load())
		})
	}
}

func TestTaskCreatingCallThatGetsNoRedirectIsOutcomeUnknown(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writeString(t, writer, `{"id":9,"state":"queued"}`)
	})
	defer cleanup()

	_, err := client.Deployments().Deploy(context.Background(), "name: cf", nil)
	require.Error(t, err)

	var answerErr *boshapi.TaskAnswerError
	require.ErrorAs(t, err, &answerErr)
	assert.Equal(t, http.StatusOK, answerErr.Status)
	assert.True(t, boshapi.IsOutcomeUnknown(err))
}

func TestPlainGetThatIsRedirectedIsAnError(t *testing.T) {
	t.Parallel()

	handler, hits := redirectOnly(t, "/deployments", "https://sso.internal/login")

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	_, err := client.Deployments().List(context.Background(), nil)
	require.Error(t, err)

	var redirectErr *boshapi.RedirectError
	require.ErrorAs(t, err, &redirectErr)
	assert.Equal(t, "https://sso.internal/login", redirectErr.Location)
	assert.False(t, boshapi.IsOutcomeUnknown(err))
	assert.EqualValues(t, 1, hits.Load())
}
