package boshapi

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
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

// TaskStateError reports that the director refused to cancel a task because
// the task is no longer queued or processing. The director answers such a
// cancel with HTTP 400 and the body "Cannot cancel task N: invalid state (X)".
// A caller treats it as "the task already finished, or a cancel already
// landed", not as a failed request.
type TaskStateError struct {
	// TaskID is the ID of the task the cancel named.
	TaskID int
	// State is the task's state as the director reported it, such as done,
	// error, cancelled, timeout, or cancelling.
	State string
}

// Error implements the error interface.
func (e *TaskStateError) Error() string {
	var msg strings.Builder

	fmt.Fprintf(&msg, "The BOSH director did not cancel task %d because the task is in state %q "+
		"(it answered DELETE /task/%d with HTTP 400: \"Cannot cancel task %d: invalid state (%s)\"). ",
		e.TaskID, e.State, e.TaskID, e.TaskID, e.State)

	if e.State == "cancelling" {
		msg.WriteString("The task is already being cancelled, so an earlier cancel landed and there is nothing more to send. ")
	} else {
		msg.WriteString("Only a queued or processing task can be cancelled, and this one has already finished. ")
	}

	fmt.Fprintf(&msg, "Check the task's state and result with GET /tasks/%d.", e.TaskID)

	return msg.String()
}
