package constants

import "time"

// Retry limits.
const (
	DefaultRetryWaitMin = 1 * time.Second
	DefaultRetryWaitMax = 30 * time.Second
)

// HTTP status codes.
const (
	HTTPStatusBadRequest = 400
)

// Task polling.
const (
	DefaultTaskPollInterval = 2 * time.Second
)

// Task states.
const (
	TaskStateQueued     = "queued"
	TaskStateProcessing = "processing"
	TaskStateDone       = "done"
	TaskStateError      = "error"
	TaskStateCancelling = "cancelling"
	TaskStateCancelled  = "cancelled"
	TaskStateTimeout    = "timeout"
)
