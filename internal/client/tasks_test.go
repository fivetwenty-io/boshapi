package client_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	. "github.com/fivetwenty-io/boshapi/internal/client"
	"github.com/fivetwenty-io/boshapi/internal/constants"
	bhttp "github.com/fivetwenty-io/boshapi/internal/http"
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

// errConnectionRefused stands in for a director that cannot be reached.
var errConnectionRefused = errors.New("connection refused")

// roundTripFunc answers requests in memory, with no network and no
// goroutines, so a poll test can run inside a synctest bubble on its fake
// clock.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// newInMemoryClient returns a client whose requests the handler answers in
// memory. Called inside a synctest bubble, every timer and deadline the
// client and the test create runs on the bubble's fake clock.
func newInMemoryClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()

	return newClientOverTransport(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		recorder := httptest.NewRecorder()
		handler(recorder, req)

		resp := recorder.Result()
		resp.Request = req

		return resp, nil
	}))
}

// newClientOverTransport returns a client that sends every request through
// transport.
func newClientOverTransport(t *testing.T, transport http.RoundTripper) *Client {
	t.Helper()

	httpClient := &http.Client{Transport: transport}

	client, err := NewWithClients(&boshapi.Config{
		DirectorURL: "https://director.example:25555",
		AccessToken: "in-memory-token",
	}, &bhttp.Clients{JSON: httpClient, Stream: httpClient})
	require.NoError(t, err)

	return client
}

// polledTaskID is the task the poll tests wait on.
const polledTaskID = 7

// taskStates answers each GET /tasks/7 with the next state in states,
// repeating the last one, and fails the test on any other request. It
// returns the number of polls so far.
func taskStates(t *testing.T, states ...string) (http.HandlerFunc, func() int64) {
	t.Helper()

	var polls atomic.Int64

	handler := func(writer http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet || req.URL.Path != fmt.Sprintf("/tasks/%d", polledTaskID) {
			t.Errorf("unexpected request %s %s", req.Method, req.URL.Path)
			writer.WriteHeader(http.StatusTeapot)

			return
		}

		poll := polls.Add(1)
		state := states[min(int(poll), len(states))-1]

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, map[string]any{
			"id":                 polledTaskID,
			taskFieldState:       state,
			taskFieldDescription: taskDescriptionCreate,
			"result":             "result of poll " + strconv.FormatInt(poll, 10),
		})
	}

	return handler, polls.Load
}

func TestPollChecksBeforeTheFirstInterval(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		handler, polls := taskStates(t, taskStateDone)
		client := newInMemoryClient(t, handler)
		start := time.Now()

		task, err := client.Tasks().PollUntilComplete(context.Background(), 7, &boshapi.PollOptions{Interval: time.Hour})
		require.NoError(t, err)
		assert.Equal(t, taskStateDone, task.State)
		assert.Zero(t, time.Since(start), "the first check must not wait for the interval")
		assert.EqualValues(t, 1, polls())
	})
}

func TestPollDefaultsToATwoSecondInterval(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		handler, polls := taskStates(t, constants.TaskStateProcessing, constants.TaskStateProcessing, taskStateDone)
		client := newInMemoryClient(t, handler)
		start := time.Now()

		_, err := client.Tasks().PollUntilComplete(context.Background(), 7, nil)
		require.NoError(t, err)
		assert.Equal(t, 4*time.Second, time.Since(start))
		assert.EqualValues(t, 3, polls())
	})
}

func TestPollStopsOnTheTimeoutState(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		handler, polls := taskStates(t, constants.TaskStateProcessing, constants.TaskStateTimeout)
		client := newInMemoryClient(t, handler)

		task, err := client.Tasks().PollUntilComplete(context.Background(), 7, &boshapi.PollOptions{Interval: time.Second})

		var taskErr *boshapi.TaskError
		require.ErrorAs(t, err, &taskErr)
		require.NotNil(t, task)
		assert.Equal(t, constants.TaskStateTimeout, task.State)
		assert.Same(t, task, taskErr.Task)
		assert.EqualValues(t, 2, polls())
		assert.Contains(t, err.Error(), `"timeout"`)
	})
}

func TestPollKeepsPollingWhileCancelling(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		handler, polls := taskStates(t,
			taskStateQueued,
			constants.TaskStateProcessing,
			constants.TaskStateCancelling,
			constants.TaskStateCancelling,
			constants.TaskStateCancelled)
		client := newInMemoryClient(t, handler)

		task, err := client.Tasks().PollUntilComplete(context.Background(), 7, &boshapi.PollOptions{Interval: time.Second})

		var taskErr *boshapi.TaskError
		require.ErrorAs(t, err, &taskErr)
		require.NotNil(t, task)
		assert.Equal(t, constants.TaskStateCancelled, task.State)
		assert.Equal(t, constants.TaskStateCancelled, taskErr.Task.State)
		assert.EqualValues(t, 5, polls())
	})
}

func TestPollKeepsPollingOnAStateItDoesNotKnow(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		handler, polls := taskStates(t, "paused", "paused", taskStateDone)
		client := newInMemoryClient(t, handler)

		task, err := client.Tasks().PollUntilComplete(context.Background(), 7, &boshapi.PollOptions{Interval: time.Second})
		require.NoError(t, err)
		assert.Equal(t, taskStateDone, task.State)
		assert.EqualValues(t, 3, polls())
	})
}

func TestPollReturnsTheTaskWithTaskError(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		handler, _ := taskStates(t, constants.TaskStateProcessing, constants.TaskStateError)
		client := newInMemoryClient(t, handler)

		task, err := client.Tasks().PollUntilComplete(context.Background(), 7, &boshapi.PollOptions{Interval: time.Second})

		var taskErr *boshapi.TaskError
		require.ErrorAs(t, err, &taskErr)
		require.NotNil(t, task, "the final task comes back with the error")
		assert.Equal(t, constants.TaskStateError, task.State)
		assert.Same(t, task, taskErr.Task)
		assert.False(t, boshapi.IsOutcomeUnknown(err))

		for _, want := range []string{"task 7", `"error"`, taskDescriptionCreate, "result of poll 2", "GET /tasks/7/output?type=debug"} {
			assert.Contains(t, err.Error(), want)
		}
	})
}

func TestPollReturnsTaskWaitErrorWhenTheContextEnds(t *testing.T) {
	t.Parallel()

	t.Run("deadline between polls", func(t *testing.T) {
		t.Parallel()

		synctest.Test(t, func(t *testing.T) {
			handler, polls := taskStates(t, taskStateQueued, constants.TaskStateProcessing)
			client := newInMemoryClient(t, handler)

			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			task, err := client.Tasks().PollUntilComplete(ctx, 7, &boshapi.PollOptions{Interval: 3 * time.Second})
			assert.Nil(t, task)

			var waitErr *boshapi.TaskWaitError
			require.ErrorAs(t, err, &waitErr)
			assert.Equal(t, 7, waitErr.TaskID)
			assert.Equal(t, constants.TaskStateProcessing, waitErr.LastState)
			require.ErrorIs(t, err, context.DeadlineExceeded)
			assert.EqualValues(t, 4, polls())

			for _, want := range []string{"task 7", `"processing"`, "not cancelled", "GET /tasks/7"} {
				assert.Contains(t, err.Error(), want)
			}
		})
	})

	t.Run("cancel while a poll is in flight", func(t *testing.T) {
		t.Parallel()

		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			var polls atomic.Int64

			client := newInMemoryClient(t, func(writer http.ResponseWriter, req *http.Request) {
				if polls.Add(1) == 2 {
					cancel()
					<-req.Context().Done()
				}

				writer.Header().Set("Content-Type", "application/json")
				writeJSON(t, writer, map[string]any{"id": 7, taskFieldState: constants.TaskStateProcessing})
			})

			_, err := client.Tasks().PollUntilComplete(ctx, 7, &boshapi.PollOptions{Interval: time.Second})

			var waitErr *boshapi.TaskWaitError
			require.ErrorAs(t, err, &waitErr)
			assert.Equal(t, constants.TaskStateProcessing, waitErr.LastState)
			require.ErrorIs(t, err, context.Canceled)
			assert.Equal(t, context.Canceled, waitErr.Err, "a context that ended is reported as the context error")
		})
	})

	t.Run("context already done", func(t *testing.T) {
		t.Parallel()

		synctest.Test(t, func(t *testing.T) {
			handler, polls := taskStates(t, constants.TaskStateProcessing)
			client := newInMemoryClient(t, handler)

			ctx, cancel := context.WithCancel(context.Background())
			cancel()

			_, err := client.Tasks().PollUntilComplete(ctx, 7, nil)

			var waitErr *boshapi.TaskWaitError
			require.ErrorAs(t, err, &waitErr)
			assert.Empty(t, waitErr.LastState)
			require.ErrorIs(t, err, context.Canceled)
			assert.Zero(t, polls())
			assert.Contains(t, err.Error(), "before its state was read")
		})
	})
}

func TestPollTimeoutOptionBoundsTheWait(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		handler, _ := taskStates(t, constants.TaskStateProcessing)
		client := newInMemoryClient(t, handler)
		start := time.Now()

		_, err := client.Tasks().PollUntilComplete(context.Background(), 7, &boshapi.PollOptions{
			Interval: 2 * time.Minute,
			Timeout:  5 * time.Minute,
		})

		var waitErr *boshapi.TaskWaitError
		require.ErrorAs(t, err, &waitErr)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, 5*time.Minute, time.Since(start))
		assert.Contains(t, err.Error(), "5m0s")
	})
}

func TestPollNeverCancelsTheDirectorTask(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var deletes atomic.Int64

		client := newInMemoryClient(t, func(writer http.ResponseWriter, req *http.Request) {
			if req.Method == http.MethodDelete &&
				(strings.HasPrefix(req.URL.Path, "/task/") || strings.HasPrefix(req.URL.Path, "/tasks/")) {
				deletes.Add(1)
				t.Errorf("polling sent %s %s", req.Method, req.URL.Path)
				writer.WriteHeader(http.StatusNoContent)

				return
			}

			writer.Header().Set("Content-Type", "application/json")
			writeJSON(t, writer, map[string]any{"id": 7, taskFieldState: constants.TaskStateProcessing})
		})

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		_, err := client.Tasks().PollUntilComplete(ctx, 7, &boshapi.PollOptions{Interval: 7 * time.Second})

		var waitErr *boshapi.TaskWaitError
		require.ErrorAs(t, err, &waitErr)

		synctest.Wait()
		assert.Zero(t, deletes.Load())
	})
}

func TestPollHasNoHiddenDeadline(t *testing.T) {
	t.Parallel()

	t.Run("a wait that outlasts 30 minutes", func(t *testing.T) {
		t.Parallel()

		synctest.Test(t, func(t *testing.T) {
			handler, polls := taskStates(t, constants.TaskStateProcessing, constants.TaskStateProcessing, taskStateDone)
			client := newInMemoryClient(t, handler)
			start := time.Now()

			task, err := client.Tasks().PollUntilComplete(context.Background(), 7, &boshapi.PollOptions{Interval: 20 * time.Minute})
			require.NoError(t, err)
			assert.Equal(t, taskStateDone, task.State)
			assert.EqualValues(t, 3, polls())
			assert.Equal(t, 40*time.Minute, time.Since(start))
		})
	})

	t.Run("a 1ms interval under a 40-minute context", func(t *testing.T) {
		t.Parallel()

		synctest.Test(t, func(t *testing.T) {
			handler, polls := taskStates(t, constants.TaskStateProcessing, constants.TaskStateProcessing, taskStateDone)
			client := newInMemoryClient(t, handler)

			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Minute)
			defer cancel()

			start := time.Now()

			task, err := client.Tasks().PollUntilComplete(ctx, 7, &boshapi.PollOptions{Interval: time.Millisecond})
			require.NoError(t, err)
			assert.Equal(t, taskStateDone, task.State)
			assert.EqualValues(t, 3, polls())
			assert.Equal(t, 2*time.Millisecond, time.Since(start))
		})
	})
}

func TestPollFailureReturnsTaskWaitErrorWithTheCause(t *testing.T) {
	t.Parallel()

	t.Run("director answers 500", func(t *testing.T) {
		t.Parallel()

		synctest.Test(t, func(t *testing.T) {
			var polls atomic.Int64

			client := newInMemoryClient(t, func(writer http.ResponseWriter, _ *http.Request) {
				writer.Header().Set("Content-Type", "application/json")

				if polls.Add(1) == 1 {
					writeJSON(t, writer, map[string]any{"id": 7, taskFieldState: constants.TaskStateProcessing})

					return
				}

				writer.WriteHeader(http.StatusInternalServerError)
				writeJSON(t, writer, map[string]any{"code": 50000, "description": "database gone"})
			})

			_, err := client.Tasks().PollUntilComplete(context.Background(), 7, &boshapi.PollOptions{Interval: time.Second})

			var waitErr *boshapi.TaskWaitError
			require.ErrorAs(t, err, &waitErr)
			assert.Equal(t, 7, waitErr.TaskID)
			assert.Equal(t, constants.TaskStateProcessing, waitErr.LastState)

			var apiErr *boshapi.APIError
			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, http.StatusInternalServerError, apiErr.StatusCode)
			assert.Contains(t, err.Error(), "database gone")
		})
	})

	t.Run("no answer from the director", func(t *testing.T) {
		t.Parallel()

		synctest.Test(t, func(t *testing.T) {
			client := newClientOverTransport(t, roundTripFunc(func(*http.Request) (*http.Response, error) {
				return nil, errConnectionRefused
			}))

			_, err := client.Tasks().PollUntilComplete(context.Background(), 7, nil)

			var waitErr *boshapi.TaskWaitError
			require.ErrorAs(t, err, &waitErr)
			assert.Equal(t, 7, waitErr.TaskID)

			var transportErr *boshapi.TransportError
			require.ErrorAs(t, err, &transportErr)
			assert.Equal(t, "/tasks/7", transportErr.Path)
			assert.False(t, boshapi.IsOutcomeUnknown(err), "a poll is a read")
		})
	})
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

func TestCancelMatchingPostsTheSelectorAsJSON(t *testing.T) {
	t.Parallel()

	var (
		posts   atomic.Int64
		gotType string
		gotBody string
	)

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		posts.Add(1)

		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/tasks/cancel", req.URL.Path)
		assert.Empty(t, req.URL.RawQuery)

		gotType = req.Header.Get("Content-Type")
		raw, err := io.ReadAll(req.Body)
		assert.NoError(t, err)

		gotBody = string(raw)

		writer.WriteHeader(http.StatusNoContent)
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	err := client.Tasks().CancelMatching(context.Background(), &boshapi.CancelTasksRequest{
		States:     []string{"queued", "processing"},
		Types:      []string{"update_deployment"},
		Deployment: "cf",
	})
	require.NoError(t, err)

	assert.EqualValues(t, 1, posts.Load())
	assert.Equal(t, "application/json", gotType)
	assert.JSONEq(t, `{"states":["queued","processing"],"types":["update_deployment"],"deployment":"cf"}`, gotBody)
}

func TestCancelMatchingRefusesARequestThatSelectsNothing(t *testing.T) {
	t.Parallel()

	requests := map[string]*boshapi.CancelTasksRequest{
		"nil":          nil,
		"zero":         {},
		"empty fields": {States: []string{}, Types: []string{}},
	}

	for name, request := range requests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var posts atomic.Int32

			handler := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				posts.Add(1)
				writer.WriteHeader(http.StatusNoContent)
			})

			client, cleanup := setupTestClient(t, handler)
			defer cleanup()

			err := client.Tasks().CancelMatching(context.Background(), request)
			require.ErrorIs(t, err, boshapi.ErrCancelSelectorRequired)
			assert.EqualValues(t, 0, posts.Load())
		})
	}
}

func TestCancelMatchingSendsQueuedWhenTheCallerAsksForIt(t *testing.T) {
	t.Parallel()

	var gotBody string

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		raw, err := io.ReadAll(req.Body)
		assert.NoError(t, err)

		gotBody = string(raw)

		writer.WriteHeader(http.StatusNoContent)
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	require.NoError(t, client.Tasks().CancelMatching(context.Background(), &boshapi.CancelTasksRequest{States: []string{"queued"}}))
	assert.JSONEq(t, `{"states":["queued"]}`, gotBody)
}

func TestCancelMatchingAcceptsADeploymentAloneOrTypesAlone(t *testing.T) {
	t.Parallel()

	for body, request := range map[string]*boshapi.CancelTasksRequest{
		`{"deployment":"cf"}`:      {Deployment: "cf"},
		`{"types":["run_errand"]}`: {Types: []string{"run_errand"}},
	} {
		var gotBody string

		handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
			raw, err := io.ReadAll(req.Body)
			assert.NoError(t, err)

			gotBody = string(raw)

			writer.WriteHeader(http.StatusNoContent)
		})

		client, cleanup := setupTestClient(t, handler)

		require.NoError(t, client.Tasks().CancelMatching(context.Background(), request))
		assert.JSONEq(t, body, gotBody)
		cleanup()
	}
}

func TestCancelMatchingTreatsOnlyA2xxAsAccepted(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Location", "/tasks/42")
		writer.WriteHeader(http.StatusFound)
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	err := client.Tasks().CancelMatching(context.Background(), &boshapi.CancelTasksRequest{States: []string{"queued"}})
	require.Error(t, err)

	var redirectErr *boshapi.RedirectError
	require.ErrorAs(t, err, &redirectErr)
	assert.Equal(t, http.MethodPost, redirectErr.Method)
	assert.Equal(t, "/tasks/cancel", redirectErr.Path)
}

func TestCancelMatchingReturnsTheDirectorsRefusalOfAState(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "text/plain")
		writer.WriteHeader(http.StatusBadRequest)
		writeString(t, writer, "done is not one of the cancellable states: queued, processing")
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	err := client.Tasks().CancelMatching(context.Background(), &boshapi.CancelTasksRequest{States: []string{"done"}})
	require.Error(t, err)

	var apiErr *boshapi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
	assert.Contains(t, apiErr.Description, "done is not one of the cancellable states")
}
