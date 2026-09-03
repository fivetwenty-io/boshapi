package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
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

func (c *tasksClient) Cancel(ctx context.Context, id int) error {
	path := "/tasks/" + strconv.Itoa(id)
	_, err := c.httpClient.Delete(ctx, path)
	if err != nil {
		return fmt.Errorf("cancelling task %d: %w", id, err)
	}

	return nil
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
