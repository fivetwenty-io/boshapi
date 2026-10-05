package client_test

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTasksClient_List(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/tasks", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, []map[string]interface{}{
			{
				"id":                 1,
				taskFieldState:       taskStateDone,
				taskFieldDescription: taskDescriptionCreate,
				"user":               testUserAdmin,
			},
		})
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	tasks, err := client.Tasks().List(ctx, nil)
	require.NoError(t, err)
	require.Len(t, tasks, 1)

	task := tasks[0]
	assert.Equal(t, 1, task.ID)
	assert.Equal(t, taskStateDone, task.State)
	assert.Equal(t, taskDescriptionCreate, task.Description)
	assert.Equal(t, testUserAdmin, task.User)
}

func TestTasksClient_ListWithOptions(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/tasks", req.URL.Path)
		assert.Equal(t, taskStateDone, req.URL.Query().Get(taskFieldState))
		assert.Equal(t, "5", req.URL.Query().Get("limit"))

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, []map[string]interface{}{})
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	opts := &boshapi.TaskListOptions{
		State: taskStateDone,
		Limit: 5,
	}
	tasks, err := client.Tasks().List(ctx, opts)
	require.NoError(t, err)
	assert.NotNil(t, tasks)
}

func TestTasksClient_Get(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/tasks/42", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, map[string]interface{}{
			"id":                 42,
			taskFieldState:       "processing",
			taskFieldDescription: "deploy",
		})
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	task, err := client.Tasks().Get(ctx, 42)
	require.NoError(t, err)
	assert.Equal(t, 42, task.ID)
	assert.Equal(t, "processing", task.State)
	assert.Equal(t, "deploy", task.Description)
}

func TestTasksClient_GetOutput(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/tasks/42/output", req.URL.Path)
		assert.Equal(t, "event", req.URL.Query().Get("type"))

		writer.Header().Set("Content-Type", "text/plain")
		writer.WriteHeader(http.StatusOK)
		writeString(t, writer, "task output log")
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	output, err := client.Tasks().GetOutput(ctx, 42, &boshapi.TaskOutputOptions{Type: "event"})
	require.NoError(t, err)
	assert.Equal(t, "task output log", output)
}

func TestTasksClient_Cancel(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)
		assert.Equal(t, "/tasks/42", req.URL.Path)

		writer.WriteHeader(http.StatusNoContent)
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	err := client.Tasks().Cancel(ctx, 42)
	require.NoError(t, err)
}

func TestTasksClient_PollUntilComplete_Done(t *testing.T) {
	t.Parallel()

	var callCount int64

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		count := atomic.AddInt64(&callCount, 1)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)

		if count == 1 {
			writeJSON(t, writer, map[string]interface{}{
				"id":           1,
				taskFieldState: "processing",
			})
		} else {
			writeJSON(t, writer, map[string]interface{}{
				"id":           1,
				taskFieldState: taskStateDone,
				"result":       "ok",
			})
		}
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	opts := &boshapi.PollOptions{
		Interval: 10 * time.Millisecond,
		Timeout:  5 * time.Second,
	}

	task, err := client.Tasks().PollUntilComplete(ctx, 1, opts)
	require.NoError(t, err)
	assert.Equal(t, taskStateDone, task.State)
	assert.Equal(t, "ok", task.Result)
}

func TestTasksClient_PollUntilComplete_Error(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, map[string]interface{}{
			"id":           1,
			taskFieldState: "error",
			"result":       "failed",
		})
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	opts := &boshapi.PollOptions{
		Interval: 10 * time.Millisecond,
		Timeout:  5 * time.Second,
	}

	_, err := client.Tasks().PollUntilComplete(ctx, 1, opts)
	require.Error(t, err)

	var taskErr *boshapi.TaskError
	assert.ErrorAs(t, err, &taskErr)
}

func TestTasksClient_PollUntilComplete_Cancelled(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, map[string]interface{}{
			"id":           1,
			taskFieldState: "cancelled",
		})
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	opts := &boshapi.PollOptions{
		Interval: 10 * time.Millisecond,
		Timeout:  5 * time.Second,
	}

	_, err := client.Tasks().PollUntilComplete(ctx, 1, opts)
	require.Error(t, err)
	assert.ErrorIs(t, err, boshapi.ErrTaskCancelled)
}

func TestTaskListSendsVerbose2WithContextID(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/tasks", req.URL.Path)
		assert.Equal(t, "context_id=ctx-42&verbose=2", req.URL.RawQuery)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, []map[string]interface{}{})
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	_, err := client.Tasks().List(context.Background(), &boshapi.TaskListOptions{ContextID: "ctx-42", Verbose: 2})
	require.NoError(t, err)
}

func TestTaskListFiltersByContextID(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "ctx-42", req.URL.Query().Get("context_id"))

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, []map[string]interface{}{{"id": 7, "context_id": "ctx-42"}})
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	tasks, err := client.Tasks().List(context.Background(), &boshapi.TaskListOptions{ContextID: "ctx-42"})
	require.NoError(t, err)
	require.Len(t, tasks, 1)
	assert.Equal(t, "ctx-42", tasks[0].ContextID)
}
