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

// redirectTo answers every request with a 302 to location.
func redirectTo(location string) func(http.ResponseWriter, *http.Request) {
	return func(writer http.ResponseWriter, _ *http.Request) {
		if location != "" {
			writer.Header().Set("Location", location)
		}

		writer.WriteHeader(http.StatusFound)
	}
}

func TestRedirectGivesTheTaskWithoutAFollowUpRequest(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, redirectTo("https://director.internal:25555/tasks/42"))
	defer server.Close()

	resp, err := boshhttp.NewClient(server.URL, nil).PostYAML(context.Background(), "/deployments", "name: cf", nil)
	require.NoError(t, err)

	require.NotNil(t, resp.Task)
	assert.Equal(t, &boshapi.Task{ID: 42, State: "queued"}, resp.Task)
	assert.EqualValues(t, 1, hits.Load(), "the task ID comes from Location, so nothing else is requested")
}

func TestRelativeLocationIsAccepted(t *testing.T) {
	t.Parallel()

	for _, location := range []string{"/tasks/7", "tasks/7", "/tasks/7/", "/tasks/7?verbose=2"} {
		server, hits := countingServer(t, redirectTo(location))

		resp, err := boshhttp.NewClient(server.URL, nil).PostYAML(context.Background(), "/deployments", "name: cf", nil)
		server.Close()
		require.NoError(t, err, "Location %q", location)

		require.NotNil(t, resp.Task, "Location %q", location)
		assert.Equal(t, 7, resp.Task.ID, "Location %q", location)
		assert.EqualValues(t, 1, hits.Load(), "Location %q", location)
	}
}

func TestRedirectWithoutATaskIDIsOutcomeUnknown(t *testing.T) {
	t.Parallel()

	for _, location := range []string{"", "/login", "/tasks/", "/tasks/abc", "/tasks/0", "/deployments/5", "https://uaa.internal/oauth/authorize"} {
		server, hits := countingServer(t, redirectTo(location))

		_, err := boshhttp.NewClient(server.URL, nil).PostYAML(context.Background(), "/deployments", "name: cf", nil)
		server.Close()
		require.Error(t, err, "Location %q", location)

		var redirectErr *boshapi.RedirectError
		require.ErrorAs(t, err, &redirectErr, "Location %q", location)
		assert.Equal(t, http.MethodPost, redirectErr.Method)
		assert.Equal(t, "/deployments", redirectErr.Path)
		assert.Equal(t, http.StatusFound, redirectErr.Status)
		assert.Equal(t, location, redirectErr.Location)
		assert.Equal(t, server.URL, redirectErr.DirectorURL)
		assert.True(t, redirectErr.Mutation)
		assert.Empty(t, redirectErr.ContextID)
		assert.True(t, boshapi.IsOutcomeUnknown(err), "Location %q", location)
		assert.EqualValues(t, 1, hits.Load(), "the request is not resent, Location %q", location)
	}
}

func TestRedirectErrorSaysWhatToCheck(t *testing.T) {
	t.Parallel()

	err := &boshapi.RedirectError{
		Method: http.MethodPost, Path: "/deployments", Status: http.StatusFound, Location: "/login",
		DirectorURL: "https://director.internal:25555", Mutation: true,
	}

	assert.Contains(t, err.Error(), "POST /deployments")
	assert.Contains(t, err.Error(), "HTTP 302")
	assert.Contains(t, err.Error(), "https://director.internal:25555")
	assert.Contains(t, err.Error(), "/login")
	assert.Contains(t, err.Error(), "may have started a task")
	assert.Contains(t, err.Error(), "recent tasks")
	assert.Contains(t, err.Error(), "does not follow redirects")

	none := &boshapi.RedirectError{Method: http.MethodPost, Path: "/deployments", Status: http.StatusFound, Mutation: true}
	assert.Contains(t, none.Error(), "no Location header")

	withID := &boshapi.RedirectError{Method: http.MethodPost, Path: "/deployments", Location: "/login", ContextID: "abc-123", Mutation: true}
	assert.Contains(t, withID.Error(), "abc-123")
}

func TestRedirectOnAPlainGetIsAnErrorThatIsNotOutcomeUnknown(t *testing.T) {
	t.Parallel()

	for _, status := range []int{http.StatusMovedPermanently, http.StatusFound, http.StatusNotModified, http.StatusTemporaryRedirect} {
		server, hits := countingServer(t, func(writer http.ResponseWriter, _ *http.Request) {
			writer.Header().Set("Location", "https://sso.internal/login")
			writer.WriteHeader(status)
		})

		resp, err := boshhttp.NewClient(server.URL, nil).Get(context.Background(), "/deployments", nil)
		server.Close()
		require.Error(t, err, "status %d", status)
		assert.Nil(t, resp, "status %d", status)

		var redirectErr *boshapi.RedirectError
		require.ErrorAs(t, err, &redirectErr, "status %d", status)
		assert.Equal(t, status, redirectErr.Status)
		assert.Equal(t, "https://sso.internal/login", redirectErr.Location)
		assert.False(t, redirectErr.Mutation)
		assert.False(t, boshapi.IsOutcomeUnknown(err), "a GET is safe to resend, status %d", status)
		assert.Contains(t, err.Error(), "https://sso.internal/login")
		assert.Contains(t, err.Error(), "does not follow redirects")
		assert.Contains(t, err.Error(), "Check the director URL")
		assert.NotContains(t, err.Error(), "may have started a task")
		assert.EqualValues(t, 1, hits.Load(), "status %d", status)
	}
}

func TestTaskCreatingCallWithoutARedirectIsOutcomeUnknown(t *testing.T) {
	t.Parallel()

	for name, answer := range map[string]struct {
		status int
		body   string
	}{
		"200 with a task body": {http.StatusOK, `{"id":5,"state":"queued"}`},
		"200 with no body":     {http.StatusOK, ""},
		"204":                  {http.StatusNoContent, ""},
		"200 with a long body": {http.StatusOK, strings.Repeat("x", 4096)},
	} {
		server, hits := countingServer(t, func(writer http.ResponseWriter, _ *http.Request) {
			writer.WriteHeader(answer.status)
			_, _ = writer.Write([]byte(answer.body))
		})

		resp, err := boshhttp.NewClient(server.URL, nil).PostYAML(context.Background(), "/deployments", "name: cf", nil)
		server.Close()
		require.NoError(t, err, name)

		_, err = resp.RequireTask()
		require.Error(t, err, name)

		var answerErr *boshapi.TaskAnswerError
		require.ErrorAs(t, err, &answerErr, name)
		assert.Equal(t, http.MethodPost, answerErr.Method, name)
		assert.Equal(t, "/deployments", answerErr.Path, name)
		assert.Equal(t, answer.status, answerErr.Status, name)
		assert.Equal(t, server.URL, answerErr.DirectorURL, name)
		assert.LessOrEqual(t, len(answerErr.Body), 1024, name)
		assert.True(t, boshapi.IsOutcomeUnknown(err), name)
		assert.Contains(t, err.Error(), fmt.Sprintf("HTTP %d", answer.status), name)
		assert.Contains(t, err.Error(), "proxy", name)
		assert.Contains(t, err.Error(), "recent tasks", name)
		assert.EqualValues(t, 1, hits.Load(), name)
	}
}
