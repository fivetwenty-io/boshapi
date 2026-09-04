package client_test

import (
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInstancesClient_List(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployments/cf/instances", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, []boshapi.Instance{
			{
				AgentID: testAgentIDABC,
				Job:     testJobWeb,
				Index:   0,
				ID:      "uuid-1",
				IPs:     []string{testIPAddress},
				State:   "running",
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	instances, err := client.Instances().List(ctx, "cf")
	require.NoError(t, err)
	require.Len(t, instances, 1)
	assert.Equal(t, testAgentIDABC, instances[0].AgentID)
	assert.Equal(t, testJobWeb, instances[0].Job)
	assert.Equal(t, 0, instances[0].Index)
	assert.Equal(t, "uuid-1", instances[0].ID)
	assert.Equal(t, []string{testIPAddress}, instances[0].IPs)
	assert.Equal(t, "running", instances[0].State)
}

func TestInstancesClient_ListDetailed(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployments/cf/instances", req.URL.Path)
		assert.Equal(t, "full", req.URL.Query().Get("format"))

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    100,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().ListDetailed(ctx, "cf")
	require.NoError(t, err)
	assert.Equal(t, 100, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestInstancesClient_Stop(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0", req.URL.Path)
		assert.Equal(t, "stopped", req.URL.Query().Get("state"))
		assert.Equal(t, "text/yaml", req.Header.Get("Content-Type"))

		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)
		assert.Empty(t, body)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    101,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().Stop(ctx, "cf", testJobWeb, "0", nil)
	require.NoError(t, err)
	assert.Equal(t, 101, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestInstancesClient_StopHard(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0", req.URL.Path)
		assert.Equal(t, "detached", req.URL.Query().Get("state"))

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    106,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().Stop(ctx, "cf", testJobWeb, "0", &boshapi.UpdateStateOptions{Hard: true})
	require.NoError(t, err)
	assert.Equal(t, 106, task.ID)
}

func TestInstancesClient_Start(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0", req.URL.Path)
		assert.Equal(t, "started", req.URL.Query().Get("state"))

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    102,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().Start(ctx, "cf", testJobWeb, "0", nil)
	require.NoError(t, err)
	assert.Equal(t, 102, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestInstancesClient_Restart(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0", req.URL.Path)
		assert.Equal(t, "restart", req.URL.Query().Get("state"))

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    103,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().Restart(ctx, "cf", testJobWeb, "0", nil)
	require.NoError(t, err)
	assert.Equal(t, 103, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestInstancesClient_Recreate(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0", req.URL.Path)
		assert.Equal(t, taskStateRecreate, req.URL.Query().Get("state"))

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    104,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().Recreate(ctx, "cf", testJobWeb, "0", nil)
	require.NoError(t, err)
	assert.Equal(t, 104, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestInstancesClient_UpdateStateWithOptions(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0", req.URL.Path)

		query := req.URL.Query()
		assert.Equal(t, taskStateRecreate, query.Get("state"))
		assert.Equal(t, "true", query.Get("skip_drain"))
		assert.Equal(t, "true", query.Get("fix"))
		assert.Equal(t, "true", query.Get("dry_run"))
		assert.Equal(t, "1", query.Get("canaries"))
		assert.Equal(t, "3", query.Get("max_in_flight"))

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    107,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().UpdateState(ctx, "cf", testJobWeb, "0", &boshapi.UpdateStateOptions{
		NewState:    taskStateRecreate,
		SkipDrain:   true,
		Fix:         true,
		DryRun:      true,
		Canaries:    "1",
		MaxInFlight: "3",
	})
	require.NoError(t, err)
	assert.Equal(t, 107, task.ID)
}

func TestInstancesClient_UpdateStateRejectsRecreateVMsCreatedBefore(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		t.Error("no request should be sent when client-side validation fails")
	})
	defer cleanup()

	ctx := context.Background()
	_, err := client.Instances().UpdateState(ctx, "cf", testJobWeb, "0", &boshapi.UpdateStateOptions{
		NewState:                 taskStateRecreate,
		RecreateVMsCreatedBefore: testTimestamp,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, boshapi.ErrRecreateVMsCreatedBeforeJobLevelOnly)
}

func TestInstancesClient_UpdateJobState(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/deployments/cf/jobs/web", req.URL.Path)
		assert.Equal(t, "text/yaml", req.Header.Get("Content-Type"))

		query := req.URL.Query()
		assert.Equal(t, taskStateRecreate, query.Get("state"))
		assert.Equal(t, testTimestamp, query.Get("recreate_vms_created_before"))

		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)
		assert.Empty(t, body)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    108,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().UpdateJobState(ctx, "cf", testJobWeb, &boshapi.UpdateStateOptions{
		NewState:                 taskStateRecreate,
		RecreateVMsCreatedBefore: testTimestamp,
	})
	require.NoError(t, err)
	assert.Equal(t, 108, task.ID)
}

func TestInstancesClient_UpdateJobStateAllJobs(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/deployments/cf/jobs/*", req.URL.Path)
		assert.Equal(t, "/deployments/cf/jobs/%2A", req.URL.EscapedPath())
		assert.Equal(t, taskStateRecreate, req.URL.Query().Get("state"))

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    109,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().UpdateJobState(ctx, "cf", "*", &boshapi.UpdateStateOptions{
		NewState: taskStateRecreate,
	})
	require.NoError(t, err)
	assert.Equal(t, 109, task.ID)
}

func TestInstancesClient_UpdateJobStateRecreateVMsCreatedBeforeRequiresRecreate(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		t.Error("no request should be sent when client-side validation fails")
	})
	defer cleanup()

	ctx := context.Background()
	_, err := client.Instances().UpdateJobState(ctx, "cf", testJobWeb, &boshapi.UpdateStateOptions{
		NewState:                 "started",
		RecreateVMsCreatedBefore: testTimestamp,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, boshapi.ErrRecreateVMsCreatedBeforeRequiresRecreateState)
}

func TestInstancesClient_UpdateJobStateInvalidRecreateVMsCreatedBefore(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		t.Error("no request should be sent when client-side validation fails")
	})
	defer cleanup()

	ctx := context.Background()
	_, err := client.Instances().UpdateJobState(ctx, "cf", testJobWeb, &boshapi.UpdateStateOptions{
		NewState:                 taskStateRecreate,
		RecreateVMsCreatedBefore: "not-a-timestamp",
	})
	require.Error(t, err)
	assert.ErrorContains(t, err, "RFC 3339")
}

func TestInstancesClient_StopInstance(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments/cf/instance_groups/web/uuid-1/actions/stop", req.URL.Path)

		query := req.URL.Query()
		assert.Equal(t, "true", query.Get("skip_drain"))
		assert.Equal(t, "true", query.Get("hard"))

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    110,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().StopInstance(ctx, "cf", testJobWeb, "uuid-1", &boshapi.StopInstanceOptions{
		SkipDrain: true,
		Hard:      true,
	})
	require.NoError(t, err)
	assert.Equal(t, 110, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestInstancesClient_StopInstanceNoOptions(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments/cf/instance_groups/web/0/actions/stop", req.URL.Path)
		assert.Empty(t, req.URL.RawQuery)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    111,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().StopInstance(ctx, "cf", testJobWeb, "0", nil)
	require.NoError(t, err)
	assert.Equal(t, 111, task.ID)
}

func TestInstancesClient_StartInstance(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments/cf/instance_groups/web/uuid-1/actions/start", req.URL.Path)
		assert.Empty(t, req.URL.RawQuery)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    112,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().StartInstance(ctx, "cf", testJobWeb, "uuid-1")
	require.NoError(t, err)
	assert.Equal(t, 112, task.ID)
}

func TestInstancesClient_RestartInstance(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments/cf/instance_groups/web/uuid-1/actions/restart", req.URL.Path)
		assert.Equal(t, "true", req.URL.Query().Get("skip_drain"))

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    113,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().RestartInstance(ctx, "cf", testJobWeb, "uuid-1", &boshapi.RestartInstanceOptions{
		SkipDrain: true,
	})
	require.NoError(t, err)
	assert.Equal(t, 113, task.ID)
}

func TestInstancesClient_RecreateInstance(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments/cf/instance_groups/web/uuid-1/actions/recreate", req.URL.Path)

		query := req.URL.Query()
		assert.Equal(t, "true", query.Get("skip_drain"))
		assert.Equal(t, "true", query.Get("ignore_unresponsive_agent"))

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    114,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().RecreateInstance(ctx, "cf", testJobWeb, "uuid-1", &boshapi.RecreateInstanceOptions{
		SkipDrain:               true,
		IgnoreUnresponsiveAgent: true,
	})
	require.NoError(t, err)
	assert.Equal(t, 114, task.ID)
}

func TestInstancesClient_RecreateInstanceViaTaskRedirect(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/deployments/cf/instance_groups/web/uuid-1/actions/recreate", func(writer http.ResponseWriter, req *http.Request) {
		writer.Header().Set("Location", "/tasks/115")
		writer.WriteHeader(http.StatusFound)
	})
	mux.HandleFunc("/tasks/115", func(writer http.ResponseWriter, req *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    115,
			State: taskStateQueued,
		})
	})

	client, cleanup := setupTestClient(t, mux.ServeHTTP)
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().RecreateInstance(ctx, "cf", testJobWeb, "uuid-1", nil)
	require.NoError(t, err)
	assert.Equal(t, 115, task.ID)
}

func TestInstancesClient_Ignore(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/deployments/cf/instance_groups/web/0/ignore", req.URL.Path)

		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)
		assert.Contains(t, string(body), `"ignore":true`)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
	})
	defer cleanup()

	ctx := context.Background()
	err := client.Instances().Ignore(ctx, "cf", testJobWeb, "0", true)
	require.NoError(t, err)
}

func TestInstancesClient_FetchLogs(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0/logs", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    105,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().FetchLogs(ctx, "cf", testJobWeb, "0", nil)
	require.NoError(t, err)
	assert.Equal(t, 105, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestInstancesClient_FetchLogs_EscapesSegments(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/deployments/a%2Fb%20c/jobs/a%2Fb%20c/a%2Fb%20c/logs", req.URL.EscapedPath())

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    106,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().FetchLogs(ctx, "a/b c", "a/b c", "a/b c", nil)
	require.NoError(t, err)
	assert.Equal(t, 106, task.ID)
}
