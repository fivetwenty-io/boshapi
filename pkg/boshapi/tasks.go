package boshapi

import (
	"net/url"
	"strconv"
	"time"
)

// Task represents a BOSH Director task.
type Task struct {
	ID             int    `json:"id"`
	State          string `json:"state"`
	Description    string `json:"description"`
	Timestamp      *int64 `json:"timestamp"`
	StartedAt      *int64 `json:"started_at"`
	Result         string `json:"result"`
	User           string `json:"user"`
	DeploymentName string `json:"deployment"`
	ContextID      string `json:"context_id"`
}

// TaskListOptions and its ToValues method are defined in query.go.

// TaskOutputOptions represents options for getting task output.
type TaskOutputOptions struct {
	Type string // "debug", "event", "result", "cpi", "none"
}

// ToValues converts TaskOutputOptions to url.Values.
func (o *TaskOutputOptions) ToValues() url.Values {
	if o == nil {
		return nil
	}

	values := url.Values{}

	if o.Type != "" {
		values.Set("type", o.Type)
	}

	return values
}

// PollOptions represents options for polling a task until completion.
type PollOptions struct {
	Interval time.Duration
	Timeout  time.Duration
}

// TaskError represents an error from a failed task.
type TaskError struct {
	Task *Task
}

// Error implements the error interface.
func (e *TaskError) Error() string {
	return "task " + strconv.Itoa(e.Task.ID) + " failed: " + e.Task.Result
}
