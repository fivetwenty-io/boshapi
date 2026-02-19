package client_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/fivetwenty-io/boshapi/v1/pkg/boshapi"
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

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		assert.Contains(t, string(body), `"new_state":"stopped"`)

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

func TestInstancesClient_Start(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPut, r.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0", r.URL.Path)

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		assert.Contains(t, string(body), `"new_state":"started"`)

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

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		assert.Contains(t, string(body), `"new_state":"restart"`)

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

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		assert.Contains(t, string(body), `"new_state":"recreate"`)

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
