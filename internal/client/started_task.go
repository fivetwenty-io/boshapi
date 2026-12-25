package client

import (
	"fmt"

	"github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
)

// startedTask returns the task that a request started. It takes the answer and
// the error of the send, the action that names the request when the send
// failed, and the kind of task that names it when the answer holds none.
func startedTask(resp *http.Response, sendErr error, action, kind string) (*boshapi.Task, error) {
	if sendErr != nil {
		return nil, fmt.Errorf("%s: %w", action, sendErr)
	}

	task, err := resp.RequireTask()
	if err != nil {
		return nil, fmt.Errorf("parsing %s task: %w", kind, err)
	}

	return task, nil
}
