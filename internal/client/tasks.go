package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	nethttp "net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
)

const (
	defaultPollInterval = 2 * time.Second
	defaultPollTimeout  = 30 * time.Minute
)

type tasksClient struct {
	httpClient *http.Client
}

func NewTasksClient(httpClient *http.Client) boshapi.TasksClient {
	return &tasksClient{httpClient: httpClient}
}

func (c *tasksClient) List(ctx context.Context, opts *boshapi.TaskListOptions) ([]boshapi.Task, error) {
	var query url.Values
	if opts != nil {
		query = opts.ToValues()
	}
	resp, err := c.httpClient.Get(ctx, "/tasks", query)
	if err != nil {
		return nil, fmt.Errorf("listing tasks: %w", err)
	}
	var tasks []boshapi.Task
	if err := json.Unmarshal(resp.Body, &tasks); err != nil {
		return nil, fmt.Errorf("parsing tasks: %w", err)
	}

	return tasks, nil
}

func (c *tasksClient) Get(ctx context.Context, id int) (*boshapi.Task, error) {
	path := "/tasks/" + strconv.Itoa(id)
	resp, err := c.httpClient.Get(ctx, path, nil)
	if err != nil {
		return nil, fmt.Errorf("getting task %d: %w", id, err)
	}
	var task boshapi.Task
	if err := json.Unmarshal(resp.Body, &task); err != nil {
		return nil, fmt.Errorf("parsing task: %w", err)
	}

	return &task, nil
}

func (c *tasksClient) GetOutput(ctx context.Context, id int, opts *boshapi.TaskOutputOptions) (string, error) {
	path := "/tasks/" + strconv.Itoa(id) + "/output"
	var query url.Values
	if opts != nil {
		query = opts.ToValues()
	}
	resp, err := c.httpClient.Get(ctx, path, query)
	if err != nil {
		return "", fmt.Errorf("getting task output: %w", err)
	}

	return string(resp.Body), nil
}

// Cancel asks the director to cancel a queued or processing task. The
// director serves the cancel on DELETE /task/{id}, the singular path of its
// TaskController, and answers 204 when it accepts it, and any 3xx answer is returned as a
// *boshapi.RedirectError, because only a 2xx confirms the cancel. When the task is no
// longer queued or processing, the director answers 400 with the body
// "Cannot cancel task N: invalid state (X)", which Cancel returns as a
// *boshapi.TaskStateError. Any other failure comes back as the HTTP client's
// error.
func (c *tasksClient) Cancel(ctx context.Context, id int) error {
	path := "/task/" + strconv.Itoa(id)

	_, err := c.httpClient.Do(ctx, &http.Request{Method: nethttp.MethodDelete, Path: path, NoTaskRedirect: true})
	if err != nil {
		if stateErr := taskStateError(id, err); stateErr != nil {
			return stateErr
		}

		return fmt.Errorf("cancelling task %d: %w", id, err)
	}

	return nil
}

// invalidStateAnswer matches the whole body of the director's 400 answer to a
// cancel of a task that is no longer queued or processing.
var invalidStateAnswer = regexp.MustCompile(`^Cannot cancel task ([1-9][0-9]*): invalid state \(([a-z_]+)\)$`)

// taskStateError returns a *boshapi.TaskStateError when err is the
// director's 400 answer that task taskID is in a state that cannot be
// cancelled, and nil for any other error.
func taskStateError(taskID int, err error) *boshapi.TaskStateError {
	var apiErr *boshapi.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != nethttp.StatusBadRequest || apiErr.Code != 0 {
		return nil
	}

	match := invalidStateAnswer.FindStringSubmatch(apiErr.Description)
	if match == nil || match[1] != strconv.Itoa(taskID) {
		return nil
	}

	return &boshapi.TaskStateError{TaskID: taskID, State: match[2]}
}

func (c *tasksClient) PollUntilComplete(ctx context.Context, taskID int, opts *boshapi.PollOptions) (*boshapi.Task, error) {
	interval := defaultPollInterval
	timeout := defaultPollTimeout
	if opts != nil {
		if opts.Interval > 0 {
			interval = opts.Interval
		}
		if opts.Timeout > 0 {
			timeout = opts.Timeout
		}
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("waiting for task: %w", ctx.Err())
		case <-timer.C:
			return nil, boshapi.ErrTaskTimeout
		case <-ticker.C:
			task, err := c.Get(ctx, taskID)
			if err != nil {
				return nil, err
			}
			switch task.State {
			case "done":
				return task, nil
			case "error":
				return task, &boshapi.TaskError{Task: task}
			case "cancelled":
				return task, boshapi.ErrTaskCancelled
			}
			// "queued", "processing" - continue polling
		}
	}
}
