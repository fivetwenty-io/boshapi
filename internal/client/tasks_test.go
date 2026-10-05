package client_test

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fivetwenty-io/boshapi/internal/constants"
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

// routeNotFoundBody is the director's answer to a route it does not serve,
// such as DELETE /tasks/42.
const routeNotFoundBody = "Endpoint '/tasks/42' not found."

func TestCancelSendsDeleteToTheSingularTaskPath(t *testing.T) {
	t.Parallel()

	var cancels atomic.Int64

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		switch {
		case req.Method == http.MethodDelete && req.URL.Path == "/task/42":
			cancels.Add(1)
			writer.WriteHeader(http.StatusNoContent)
		default:
			writer.Header().Set("Content-Type", "text/plain")
			writer.WriteHeader(http.StatusNotFound)
			writeString(t, writer, routeNotFoundBody)
		}
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	err := client.Tasks().Cancel(context.Background(), 42)
	require.NoError(t, err)
	assert.EqualValues(t, 1, cancels.Load())
}

func TestCancelTreatsOnlyA2xxAsAccepted(t *testing.T) {
	t.Parallel()

	for _, status := range []int{http.StatusFound, http.StatusMovedPermanently, http.StatusSeeOther} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()

			handler := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.Header().Set("Location", "/tasks/42")
				writer.WriteHeader(status)
			})

			client, cleanup := setupTestClient(t, handler)
			defer cleanup()

			err := client.Tasks().Cancel(context.Background(), 42)
			require.Error(t, err)

			var redirectErr *boshapi.RedirectError
			require.ErrorAs(t, err, &redirectErr)
			assert.Equal(t, http.MethodDelete, redirectErr.Method)
			assert.Equal(t, "/task/42", redirectErr.Path)
			assert.Equal(t, status, redirectErr.Status)
			assert.Equal(t, "/tasks/42", redirectErr.Location)
			assert.Contains(t, err.Error(), "cancelling task 42")
			assert.NotContains(t, err.Error(), "accepted")
		})
	}
}

func TestCancelOfAFinishedTaskReturnsTaskStateError(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)
		assert.Equal(t, "/task/42", req.URL.Path)

		writer.Header().Set("Content-Type", "text/html;charset=utf-8")
		writer.WriteHeader(http.StatusBadRequest)
		writeString(t, writer, "Cannot cancel task 42: invalid state (done)")
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	err := client.Tasks().Cancel(context.Background(), 42)
	require.Error(t, err)

	var stateErr *boshapi.TaskStateError
	require.ErrorAs(t, err, &stateErr)
	assert.Equal(t, 42, stateErr.TaskID)
	assert.Equal(t, taskStateDone, stateErr.State)

	var apiErr *boshapi.APIError
	assert.NotErrorAs(t, err, &apiErr, "a task that is not running is not an API failure")
	assert.False(t, boshapi.IsOutcomeUnknown(err))
	assert.Contains(t, err.Error(), "task 42")
	assert.Contains(t, err.Error(), `"done"`)
	assert.Contains(t, err.Error(), "Cannot cancel task 42: invalid state (done)")
	assert.Contains(t, err.Error(), "GET /tasks/42")
}

func TestCancelOfACancellingTaskSaysTheCancelLanded(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusBadRequest)
		writeString(t, writer, "Cannot cancel task 42: invalid state (cancelling)")
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	err := client.Tasks().Cancel(context.Background(), 42)

	var stateErr *boshapi.TaskStateError
	require.ErrorAs(t, err, &stateErr)
	assert.Equal(t, constants.TaskStateCancelling, stateErr.State)
	assert.Contains(t, err.Error(), "already being cancelled")
}

func TestCancelKeepsAnyOther400AsAPIError(t *testing.T) {
	t.Parallel()

	bodies := map[string]string{
		"another task's ID":  "Cannot cancel task 43: invalid state (done)",
		"text before":        "Error: Cannot cancel task 42: invalid state (done)",
		"text after":         "Cannot cancel task 42: invalid state (done). Try again",
		"no state":           "Cannot cancel task 42: invalid state ()",
		"JSON error":         `{"code":40000,"description":"Cannot cancel task 42: invalid state (done) and more"}`,
		"unrelated text":     "Bad request",
		"state with a space": "Cannot cancel task 42: invalid state (not done)",
	}

	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handler := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.WriteHeader(http.StatusBadRequest)
				writeString(t, writer, body)
			})

			client, cleanup := setupTestClient(t, handler)
			defer cleanup()

			err := client.Tasks().Cancel(context.Background(), 42)

			var stateErr *boshapi.TaskStateError
			assert.NotErrorAs(t, err, &stateErr, "body %q must not parse as a task state", body)

			var apiErr *boshapi.APIError
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
			assert.Equal(t, "/task/42", apiErr.Path)
		})
	}
}

func TestCancelKeepsTheInvalidStateTextOnOtherStatusesAsAPIError(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusConflict)
		writeString(t, writer, "Cannot cancel task 42: invalid state (done)")
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	err := client.Tasks().Cancel(context.Background(), 42)

	var stateErr *boshapi.TaskStateError
	assert.NotErrorAs(t, err, &stateErr)

	var apiErr *boshapi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusConflict, apiErr.StatusCode)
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
