package http_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	boshhttp "github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// redirectWith answers every request with status and a Location of
// https://director.internal:25555/tasks/167614, the way a director does.
func redirectWith(status int) func(http.ResponseWriter, *http.Request) {
	return func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Location", "https://director.internal:25555/tasks/167614")
		writer.WriteHeader(status)
	}
}

// mutatingCalls sends one mutating request of each kind the client has: a
// JSON body, a YAML body, and a streamed upload.
func mutatingCalls() map[string]func(*boshhttp.Client) (*boshhttp.Response, error) {
	return map[string]func(*boshhttp.Client) (*boshhttp.Response, error){
		"JSON": func(client *boshhttp.Client) (*boshhttp.Response, error) {
			return client.Post(context.Background(), "/deployments/cf/errands/smoke/runs", map[string]any{"keep_alive": true})
		},
		"JSON PUT": func(client *boshhttp.Client) (*boshhttp.Response, error) {
			return client.Put(context.Background(), "/deployments/cf/jobs/*", map[string]any{"state": "started"})
		},
		"YAML": func(client *boshhttp.Client) (*boshhttp.Response, error) {
			return client.PostYAML(context.Background(), "/deployments", "name: cf", nil)
		},
		"YAML PUT": func(client *boshhttp.Client) (*boshhttp.Response, error) {
			return client.PutYAML(context.Background(), "/deployments/cf/jobs/*", "name: cf", nil)
		},
		"upload stream": func(client *boshhttp.Client) (*boshhttp.Response, error) {
			return client.PostStream(context.Background(), "/releases", nil, tarballType, strings.NewReader("tarball"), int64(len("tarball")))
		},
	}
}

func TestSeeOtherToATaskGivesTheTaskOnEveryMutatingPath(t *testing.T) {
	t.Parallel()

	for name, call := range mutatingCalls() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server, hits := countingServer(t, redirectWith(http.StatusSeeOther))

			resp, err := call(boshhttp.NewClient(server.URL, nil))
			require.NoError(t, err)
			require.NotNil(t, resp.Task)
			assert.Equal(t, &boshapi.Task{ID: 167614, State: "queued"}, resp.Task)
			assert.EqualValues(t, 1, hits.Load(), "the task ID comes from Location, so nothing else is requested")
		})
	}
}

func TestOtherRedirectsToATaskAreStillRefusedOnEveryMutatingPath(t *testing.T) {
	t.Parallel()

	statuses := []int{
		http.StatusMovedPermanently, http.StatusTemporaryRedirect, http.StatusPermanentRedirect,
		http.StatusMultipleChoices, http.StatusUseProxy,
	}

	for name, call := range mutatingCalls() {
		for _, status := range statuses {
			t.Run(fmt.Sprintf("%s %d", name, status), func(t *testing.T) {
				t.Parallel()

				server, hits := countingServer(t, redirectWith(status))

				resp, err := call(boshhttp.NewClient(server.URL, nil))
				require.Error(t, err)
				assert.Nil(t, resp)

				var redirectErr *boshapi.RedirectError
				require.ErrorAs(t, err, &redirectErr)
				assert.Equal(t, status, redirectErr.Status)
				assert.True(t, redirectErr.Mutation)
				assert.True(t, boshapi.IsOutcomeUnknown(err))
				assert.Contains(t, err.Error(), fmt.Sprintf("HTTP %d", status))
				assert.EqualValues(t, 1, hits.Load(), "the redirect is never followed")
			})
		}
	}
}

func TestSeeOtherOnARequestThatTakesNoTaskRedirectIsRefused(t *testing.T) {
	t.Parallel()

	for _, status := range []int{http.StatusFound, http.StatusSeeOther} {
		server, hits := countingServer(t, redirectWith(status))

		resp, err := boshhttp.NewClient(server.URL, nil).Do(context.Background(), &boshhttp.Request{
			Method: http.MethodDelete, Path: "/task/42", NoTaskRedirect: true,
		})
		server.Close()
		require.Error(t, err, "status %d", status)
		assert.Nil(t, resp)

		var redirectErr *boshapi.RedirectError
		require.ErrorAs(t, err, &redirectErr, "status %d", status)
		assert.Equal(t, status, redirectErr.Status)
		assert.False(t, redirectErr.Mutation, "a request with no task has no task to read")
		assert.EqualValues(t, 1, hits.Load())
	}
}

func TestSeeOtherWithoutATaskIDIsOutcomeUnknownAndNamesTheStatus(t *testing.T) {
	t.Parallel()

	server, _ := countingServer(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Location", "/login")
		writer.WriteHeader(http.StatusSeeOther)
	})

	_, err := boshhttp.NewClient(server.URL, nil).PostYAML(context.Background(), "/deployments", "name: cf", nil)

	var redirectErr *boshapi.RedirectError
	require.ErrorAs(t, err, &redirectErr)
	assert.Equal(t, http.StatusSeeOther, redirectErr.Status)
	assert.True(t, boshapi.IsOutcomeUnknown(err))
}

func TestRedirectErrorDoesNotBlameAMissingTaskIDForAStatusItRefuses(t *testing.T) {
	t.Parallel()

	err := &boshapi.RedirectError{
		Method: http.MethodPut, Path: "/deployments/cf/jobs/*", Status: http.StatusTemporaryRedirect,
		Location: "https://director.internal:25555/tasks/167627", DirectorURL: "https://director.internal:25555", Mutation: true,
	}

	assert.Contains(t, err.Error(), "HTTP 307")
	assert.NotContains(t, err.Error(), "does not end in /tasks/<id>")
	assert.Contains(t, err.Error(), "reads a task ID only from a 302 or 303 to /tasks/<id>")
	assert.Contains(t, err.Error(), "may have started a task")
}
