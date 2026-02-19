package client_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fivetwenty-io/boshapi/v1/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTasksClient_List(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/tasks", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode([]map[string]interface{}{
			{
				"id":          1,
				"state":       "done",
				"description": "create deployment",
				"user":        "admin",
			},
		})
	})

	c, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	tasks, err := c.Tasks().List(ctx, nil)
	require.NoError(t, err)
	require.Len(t, tasks, 1)

	task := tasks[0]
	assert.Equal(t, 1, task.ID)
	assert.Equal(t, "done", task.State)
	assert.Equal(t, "create deployment", task.Description)
	assert.Equal(t, "admin", task.User)
}

func TestTasksClient_ListWithOptions(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/tasks", r.URL.Path)
		assert.Equal(t, "done", r.URL.Query().Get("state"))
		assert.Equal(t, "5", r.URL.Query().Get("limit"))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode([]map[string]interface{}{})
	})

	c, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	opts := &boshapi.TaskListOptions{
		State: "done",
		Limit: 5,
	}
	tasks, err := c.Tasks().List(ctx, opts)
	require.NoError(t, err)
	assert.NotNil(t, tasks)
}

func TestTasksClient_Get(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/tasks/42", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"id":          42,
			"state":       "processing",
			"description": "deploy",
		})
	})

	c, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	task, err := c.Tasks().Get(ctx, 42)
	require.NoError(t, err)
	assert.Equal(t, 42, task.ID)
	assert.Equal(t, "processing", task.State)
	assert.Equal(t, "deploy", task.Description)
}

func TestTasksClient_GetOutput(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/tasks/42/output", r.URL.Path)
		assert.Equal(t, "event", r.URL.Query().Get("type"))

		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, "task output log")
	})

	c, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	output, err := c.Tasks().GetOutput(ctx, 42, &boshapi.TaskOutputOptions{Type: "event"})
	require.NoError(t, err)
	assert.Equal(t, "task output log", output)
}

func TestTasksClient_Cancel(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/tasks/42", r.URL.Path)

		w.WriteHeader(http.StatusNoContent)
	})

	c, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	err := c.Tasks().Cancel(ctx, 42)
	require.NoError(t, err)
}

func TestTasksClient_PollUntilComplete_Done(t *testing.T) {
	t.Parallel()

	var callCount int64

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count := atomic.AddInt64(&callCount, 1)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)

		if count == 1 {
			json.NewEncoder(w).Encode(map[string]interface{}{
				"id":    1,
				"state": "processing",
			})
		} else {
			json.NewEncoder(w).Encode(map[string]interface{}{
				"id":     1,
				"state":  "done",
				"result": "ok",
			})
		}
	})

	c, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	opts := &boshapi.PollOptions{
		Interval: 10 * time.Millisecond,
		Timeout:  5 * time.Second,
	}

	task, err := c.Tasks().PollUntilComplete(ctx, 1, opts)
	require.NoError(t, err)
	assert.Equal(t, "done", task.State)
	assert.Equal(t, "ok", task.Result)
}

func TestTasksClient_PollUntilComplete_Error(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"id":     1,
			"state":  "error",
			"result": "failed",
		})
	})

	c, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	opts := &boshapi.PollOptions{
		Interval: 10 * time.Millisecond,
		Timeout:  5 * time.Second,
	}

	_, err := c.Tasks().PollUntilComplete(ctx, 1, opts)
	require.Error(t, err)
	assert.IsType(t, &boshapi.TaskError{}, err)
}

func TestTasksClient_PollUntilComplete_Cancelled(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"id":    1,
			"state": "cancelled",
		})
	})

	c, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	opts := &boshapi.PollOptions{
		Interval: 10 * time.Millisecond,
		Timeout:  5 * time.Second,
	}

	_, err := c.Tasks().PollUntilComplete(ctx, 1, opts)
	require.Error(t, err)
	assert.ErrorIs(t, err, boshapi.ErrTaskCancelled)
}
