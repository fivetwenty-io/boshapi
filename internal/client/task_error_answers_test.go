package client_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"

	. "github.com/fivetwenty-io/boshapi/internal/client"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAnErrorAnswerToATaskCreatingCallStaysAnAPIError pins that a 4xx or a
// 5xx answer to a request that starts a task is the director's own error,
// and is not reported as a task answer that was not a redirect, a redirect,
// or a transport failure.
func TestAnErrorAnswerToATaskCreatingCallStaysAnAPIError(t *testing.T) {
	t.Parallel()

	calls := map[string]func(context.Context, *Client) (*boshapi.Task, error){
		"a mutation": func(ctx context.Context, client *Client) (*boshapi.Task, error) {
			return client.Deployments().Deploy(ctx, "name: cf", nil)
		},
		"a GET that starts a task": func(ctx context.Context, client *Client) (*boshapi.Task, error) {
			return client.Instances().ListDetailed(ctx, "cf")
		},
	}

	statuses := []int{
		http.StatusBadRequest,
		http.StatusForbidden,
		http.StatusNotFound,
		http.StatusConflict,
		http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout,
	}

	for callName, call := range calls {
		for _, status := range statuses {
			t.Run(fmt.Sprintf("%s answered %d", callName, status), func(t *testing.T) {
				t.Parallel()

				handler, hits := answerAndCount(status, `{"code":40001,"description":"the director said no"}`)

				client, cleanup := setupTestClient(t, handler)
				defer cleanup()

				task, err := call(context.Background(), client)
				require.Error(t, err)
				assert.Nil(t, task)

				var apiErr *boshapi.APIError

				require.ErrorAs(t, err, &apiErr)
				assert.Equal(t, status, apiErr.StatusCode)
				assert.Equal(t, 40001, apiErr.Code)
				assert.Equal(t, "the director said no", apiErr.Description)
				assert.True(t, apiErr.Mutation, "a task-creating call is not safe to resend")

				var (
					answerErr    *boshapi.TaskAnswerError
					redirectErr  *boshapi.RedirectError
					transportErr *boshapi.TransportError
				)

				assert.False(t, errors.As(err, &answerErr), "got a TaskAnswerError: %v", err)
				assert.False(t, errors.As(err, &redirectErr), "got a RedirectError: %v", err)
				assert.False(t, errors.As(err, &transportErr), "got a TransportError: %v", err)
				assert.EqualValues(t, 1, hits.Load(), "an error answer is not resent")
			})
		}
	}
}

// answerAndCount answers every request with status and body, and counts the
// requests it received.
func answerAndCount(status int, body string) (http.HandlerFunc, *atomic.Int32) {
	var hits atomic.Int32

	return func(writer http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		writer.WriteHeader(status)
		_, _ = writer.Write([]byte(body))
	}, &hits
}
