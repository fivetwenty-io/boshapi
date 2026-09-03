package client_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInstancesClient_List(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/deployments/cf/instances", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode([]boshapi.Instance{
			{
				AgentID: "abc",
				Job:     "web",
				Index:   0,
				ID:      "uuid-1",
				IPs:     []string{"10.0.0.1"},
				State:   "running",
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	instances, err := client.Instances().List(ctx, "cf")
	require.NoError(t, err)
	require.Len(t, instances, 1)
	assert.Equal(t, "abc", instances[0].AgentID)
	assert.Equal(t, "web", instances[0].Job)
	assert.Equal(t, 0, instances[0].Index)
	assert.Equal(t, "uuid-1", instances[0].ID)
	assert.Equal(t, []string{"10.0.0.1"}, instances[0].IPs)
	assert.Equal(t, "running", instances[0].State)
}

func TestInstancesClient_ListDetailed(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/deployments/cf/instances", r.URL.Path)
		assert.Equal(t, "full", r.URL.Query().Get("format"))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    100,
			State: "queued",
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().ListDetailed(ctx, "cf")
	require.NoError(t, err)
	assert.Equal(t, 100, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestInstancesClient_Stop(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPut, r.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0", r.URL.Path)
		assert.Equal(t, "stopped", r.URL.Query().Get("state"))
		assert.Equal(t, "text/yaml", r.Header.Get("Content-Type"))

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		assert.Empty(t, body)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    101,
			State: "queued",
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().Stop(ctx, "cf", "web", "0", nil)
	require.NoError(t, err)
	assert.Equal(t, 101, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestInstancesClient_StopHard(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPut, r.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0", r.URL.Path)
		assert.Equal(t, "detached", r.URL.Query().Get("state"))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    106,
			State: "queued",
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().Stop(ctx, "cf", "web", "0", &boshapi.UpdateStateOptions{Hard: true})
	require.NoError(t, err)
	assert.Equal(t, 106, task.ID)
}

func TestInstancesClient_Start(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPut, r.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0", r.URL.Path)
		assert.Equal(t, "started", r.URL.Query().Get("state"))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    102,
			State: "queued",
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().Start(ctx, "cf", "web", "0", nil)
	require.NoError(t, err)
	assert.Equal(t, 102, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestInstancesClient_Restart(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPut, r.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0", r.URL.Path)
		assert.Equal(t, "restart", r.URL.Query().Get("state"))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    103,
			State: "queued",
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().Restart(ctx, "cf", "web", "0", nil)
	require.NoError(t, err)
	assert.Equal(t, 103, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestInstancesClient_Recreate(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPut, r.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0", r.URL.Path)
		assert.Equal(t, "recreate", r.URL.Query().Get("state"))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    104,
			State: "queued",
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().Recreate(ctx, "cf", "web", "0", nil)
	require.NoError(t, err)
	assert.Equal(t, 104, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestInstancesClient_UpdateStateWithOptions(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPut, r.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0", r.URL.Path)

		q := r.URL.Query()
		assert.Equal(t, "recreate", q.Get("state"))
		assert.Equal(t, "true", q.Get("skip_drain"))
		assert.Equal(t, "true", q.Get("fix"))
		assert.Equal(t, "true", q.Get("dry_run"))
		assert.Equal(t, "1", q.Get("canaries"))
		assert.Equal(t, "3", q.Get("max_in_flight"))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    107,
			State: "queued",
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().UpdateState(ctx, "cf", "web", "0", &boshapi.UpdateStateOptions{
		NewState:    "recreate",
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

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("no request should be sent when client-side validation fails")
	})
	defer cleanup()

	ctx := context.Background()
	_, err := client.Instances().UpdateState(ctx, "cf", "web", "0", &boshapi.UpdateStateOptions{
		NewState:                 "recreate",
		RecreateVMsCreatedBefore: "2026-01-02T15:04:05Z",
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, boshapi.ErrRecreateVMsCreatedBeforeJobLevelOnly)
}

func TestInstancesClient_UpdateJobState(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPut, r.Method)
		assert.Equal(t, "/deployments/cf/jobs/web", r.URL.Path)
		assert.Equal(t, "text/yaml", r.Header.Get("Content-Type"))

		q := r.URL.Query()
		assert.Equal(t, "recreate", q.Get("state"))
		assert.Equal(t, "2026-01-02T15:04:05Z", q.Get("recreate_vms_created_before"))

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		assert.Empty(t, body)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    108,
			State: "queued",
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().UpdateJobState(ctx, "cf", "web", &boshapi.UpdateStateOptions{
		NewState:                 "recreate",
		RecreateVMsCreatedBefore: "2026-01-02T15:04:05Z",
	})
	require.NoError(t, err)
	assert.Equal(t, 108, task.ID)
}

func TestInstancesClient_UpdateJobStateAllJobs(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPut, r.Method)
		assert.Equal(t, "/deployments/cf/jobs/*", r.URL.Path)
		assert.Equal(t, "recreate", r.URL.Query().Get("state"))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    109,
			State: "queued",
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().UpdateJobState(ctx, "cf", "*", &boshapi.UpdateStateOptions{
		NewState: "recreate",
	})
	require.NoError(t, err)
	assert.Equal(t, 109, task.ID)
}

func TestInstancesClient_UpdateJobStateRecreateVMsCreatedBeforeRequiresRecreate(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("no request should be sent when client-side validation fails")
	})
	defer cleanup()

	ctx := context.Background()
	_, err := client.Instances().UpdateJobState(ctx, "cf", "web", &boshapi.UpdateStateOptions{
		NewState:                 "started",
		RecreateVMsCreatedBefore: "2026-01-02T15:04:05Z",
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, boshapi.ErrRecreateVMsCreatedBeforeRequiresRecreateState)
}

func TestInstancesClient_UpdateJobStateInvalidRecreateVMsCreatedBefore(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("no request should be sent when client-side validation fails")
	})
	defer cleanup()

	ctx := context.Background()
	_, err := client.Instances().UpdateJobState(ctx, "cf", "web", &boshapi.UpdateStateOptions{
		NewState:                 "recreate",
		RecreateVMsCreatedBefore: "not-a-timestamp",
	})
	require.Error(t, err)
	assert.ErrorContains(t, err, "RFC 3339")
}

func TestInstancesClient_StopInstance(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/deployments/cf/instance_groups/web/uuid-1/actions/stop", r.URL.Path)

		q := r.URL.Query()
		assert.Equal(t, "true", q.Get("skip_drain"))
		assert.Equal(t, "true", q.Get("hard"))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    110,
			State: "queued",
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().StopInstance(ctx, "cf", "web", "uuid-1", &boshapi.StopInstanceOptions{
		SkipDrain: true,
		Hard:      true,
	})
	require.NoError(t, err)
	assert.Equal(t, 110, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestInstancesClient_StopInstanceNoOptions(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/deployments/cf/instance_groups/web/0/actions/stop", r.URL.Path)
		assert.Empty(t, r.URL.RawQuery)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    111,
			State: "queued",
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().StopInstance(ctx, "cf", "web", "0", nil)
	require.NoError(t, err)
	assert.Equal(t, 111, task.ID)
}

func TestInstancesClient_StartInstance(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/deployments/cf/instance_groups/web/uuid-1/actions/start", r.URL.Path)
		assert.Empty(t, r.URL.RawQuery)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    112,
			State: "queued",
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().StartInstance(ctx, "cf", "web", "uuid-1")
	require.NoError(t, err)
	assert.Equal(t, 112, task.ID)
}

func TestInstancesClient_RestartInstance(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/deployments/cf/instance_groups/web/uuid-1/actions/restart", r.URL.Path)
		assert.Equal(t, "true", r.URL.Query().Get("skip_drain"))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    113,
			State: "queued",
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().RestartInstance(ctx, "cf", "web", "uuid-1", &boshapi.RestartInstanceOptions{
		SkipDrain: true,
	})
	require.NoError(t, err)
	assert.Equal(t, 113, task.ID)
}

func TestInstancesClient_RecreateInstance(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/deployments/cf/instance_groups/web/uuid-1/actions/recreate", r.URL.Path)

		q := r.URL.Query()
		assert.Equal(t, "true", q.Get("skip_drain"))
		assert.Equal(t, "true", q.Get("ignore_unresponsive_agent"))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    114,
			State: "queued",
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().RecreateInstance(ctx, "cf", "web", "uuid-1", &boshapi.RecreateInstanceOptions{
		SkipDrain:               true,
		IgnoreUnresponsiveAgent: true,
	})
	require.NoError(t, err)
	assert.Equal(t, 114, task.ID)
}

func TestInstancesClient_RecreateInstanceViaTaskRedirect(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/deployments/cf/instance_groups/web/uuid-1/actions/recreate", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/tasks/115")
		w.WriteHeader(http.StatusFound)
	})
	mux.HandleFunc("/tasks/115", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    115,
			State: "queued",
		})
	})

	client, cleanup := setupTestClient(t, mux.ServeHTTP)
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().RecreateInstance(ctx, "cf", "web", "uuid-1", nil)
	require.NoError(t, err)
	assert.Equal(t, 115, task.ID)
}

func TestInstancesClient_Ignore(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPut, r.Method)
		assert.Equal(t, "/deployments/cf/instance_groups/web/0/ignore", r.URL.Path)

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		assert.Contains(t, string(body), `"ignore":true`)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
	})
	defer cleanup()

	ctx := context.Background()
	err := client.Instances().Ignore(ctx, "cf", "web", "0", true)
	require.NoError(t, err)
}

func TestInstancesClient_FetchLogs(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0/logs", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    105,
			State: "queued",
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().FetchLogs(ctx, "cf", "web", "0", nil)
	require.NoError(t, err)
	assert.Equal(t, 105, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestInstancesClient_FetchLogs_EscapesSegments(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/deployments/a%2Fb%20c/jobs/a%2Fb%20c/a%2Fb%20c/logs", req.URL.EscapedPath())

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		assert.NoError(t, json.NewEncoder(writer).Encode(boshapi.Task{
			ID:    106,
			State: "queued",
		}))
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Instances().FetchLogs(ctx, "a/b c", "a/b c", "a/b c", nil)
	require.NoError(t, err)
	assert.Equal(t, 106, task.ID)
}
