package boshapi_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	boshhttp "github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// directorAnswers returns the error the HTTP client builds when a director
// answers GET /probe with the given status and body.
func directorAnswers(t *testing.T, status int, body string) error {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(status)
		_, err := writer.Write([]byte(body))
		assert.NoError(t, err)
	}))
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)
	_, err := client.Get(context.Background(), "/probe", nil)
	require.Error(t, err)

	return err
}

func TestIsNotFoundMatchesDeploymentNotFoundCode(t *testing.T) {
	t.Parallel()

	err := directorAnswers(t, http.StatusNotFound,
		`{"code":70000,"description":"Deployment 'x' doesn't exist"}`)

	assert.True(t, boshapi.IsNotFound(err))
	assert.False(t, boshapi.IsRouteNotFound(err))
}

func TestIsNotFoundIgnoresAPlainEndpoint404(t *testing.T) {
	t.Parallel()

	err := directorAnswers(t, http.StatusNotFound, "Endpoint '/tasks/42' not found.")

	assert.False(t, boshapi.IsNotFound(err))
}

func TestIsRouteNotFoundMatchesAPlainEndpoint404(t *testing.T) {
	t.Parallel()

	err := directorAnswers(t, http.StatusNotFound, "Endpoint '/tasks/42' not found.")

	assert.True(t, boshapi.IsRouteNotFound(err))

	var apiErr *boshapi.APIError
	require.True(t, errors.As(err, &apiErr))
	assert.Equal(t, "Endpoint '/tasks/42' not found.", apiErr.Description)
}

func TestIsUnauthorizedAndForbiddenMatchABareStatus(t *testing.T) {
	t.Parallel()

	bare401 := directorAnswers(t, http.StatusUnauthorized, "")
	bare403 := directorAnswers(t, http.StatusForbidden, "")

	assert.True(t, boshapi.IsUnauthorized(bare401))
	assert.False(t, boshapi.IsForbidden(bare401))
	assert.True(t, boshapi.IsForbidden(bare403))
	assert.False(t, boshapi.IsUnauthorized(bare403))
}

// TestAScopeDenialIsForbiddenNotUnauthorized pins the split the director
// makes. It answers a missing or invalid token with a plain 401 and no code,
// and an authenticated user who lacks the scope with a 401 that carries code
// 600000, UnauthorizedToAccessDeployment. 810009 is a 403 for a link provider
// that is not shared.
func TestAScopeDenialIsForbiddenNotUnauthorized(t *testing.T) {
	t.Parallel()

	scopeDenied := directorAnswers(t, http.StatusUnauthorized,
		`{"code":600000,"description":"Not authorized to access deployment"}`)
	forbidden := directorAnswers(t, http.StatusForbidden,
		`{"code":810009,"description":"Link provider is not shared"}`)

	assert.Equal(t, 600000, boshapi.ErrorCodeUnauthorizedToAccessDeployment)
	assert.False(t, boshapi.IsUnauthorized(scopeDenied))
	assert.True(t, boshapi.IsForbidden(scopeDenied))
	assert.True(t, boshapi.IsForbidden(forbidden))
	assert.False(t, boshapi.IsUnauthorized(forbidden))
}

func TestACodedNotFoundIsNeitherUnauthorizedNorForbidden(t *testing.T) {
	t.Parallel()

	// Code 10000 is TaskNotFound and 10001 is TaskCancelled.
	err := directorAnswers(t, http.StatusNotFound, `{"code":10000,"description":"Task 9 not found"}`)

	assert.True(t, boshapi.IsNotFound(err))
	assert.False(t, boshapi.IsUnauthorized(err))
	assert.False(t, boshapi.IsForbidden(err))
}

func TestIsNotFoundMatchesEveryCodedNotFound(t *testing.T) {
	t.Parallel()

	// Codes the director answers with 404, from its error table.
	for _, code := range []int{10000, 20000, 30005, 30006, 50003, 70000, 70001, 70009, 100002, 110003, 440012, 810000} {
		body := fmt.Sprintf(`{"code":%d,"description":"gone"}`, code)

		assert.True(t, boshapi.IsNotFound(directorAnswers(t, http.StatusNotFound, body)), "code %d", code)
	}
}

func TestIsNotFoundIgnoresACodedAnswerThatIsNot404(t *testing.T) {
	t.Parallel()

	// 60000 is PackageInvalidArchive, a 400.
	err := directorAnswers(t, http.StatusBadRequest, `{"code":60000,"description":"Invalid package archive"}`)

	assert.False(t, boshapi.IsNotFound(err))
}

func TestErrorCodesMatchTheDirectorTable(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 10000, boshapi.ErrorCodeTaskNotFound)
	assert.Equal(t, 20000, boshapi.ErrorCodeUserNotFound)
	assert.Equal(t, 70000, boshapi.ErrorCodeDeploymentNotFound)
	assert.Equal(t, 70001, boshapi.ErrorCodeInstanceNotFound)
	assert.Equal(t, 440010, boshapi.ErrorCodeBadConfigRequest)
}

func TestConfigNotFoundErrorIsNotFound(t *testing.T) {
	t.Parallel()

	err := fmt.Errorf("getting config: %w", &boshapi.ConfigNotFoundError{ID: "7"})

	assert.True(t, boshapi.IsNotFound(err))
	assert.ErrorIs(t, err, boshapi.ErrNotFound)
	assert.False(t, boshapi.IsRouteNotFound(err))
}

// errDialRefused stands in for a dial failure.
var errDialRefused = errors.New("dial tcp: connection refused")

const (
	deploymentsPath = "/deployments"
	infoPath        = "/info"
)

func TestIsOutcomeUnknownForASentMutation(t *testing.T) {
	t.Parallel()

	sent := &boshapi.TransportError{Method: http.MethodPut, Path: "/deployments/cf/jobs/web", Mutation: true, Sent: true, Err: io.EOF}
	unsent := &boshapi.TransportError{Method: http.MethodPut, Path: "/deployments/cf/jobs/web", Mutation: true, Err: io.EOF}
	read := &boshapi.TransportError{Method: http.MethodGet, Path: deploymentsPath, Sent: true, Err: io.EOF}

	assert.True(t, boshapi.IsOutcomeUnknown(sent))
	assert.True(t, boshapi.IsOutcomeUnknown(fmt.Errorf("updating web: %w", sent)))
	assert.False(t, boshapi.IsOutcomeUnknown(unsent))
	assert.False(t, boshapi.IsOutcomeUnknown(read))
	assert.False(t, boshapi.IsOutcomeUnknown(io.EOF))
	assert.False(t, boshapi.IsOutcomeUnknown(nil))
}

func TestIsOutcomeUnknownIsFalseWhenTheBodyWasCutShort(t *testing.T) {
	t.Parallel()

	cut := &boshapi.TransportError{
		Method: http.MethodPost, Path: "/releases", Mutation: true, Sent: true, BodyCutShort: true, Err: io.ErrUnexpectedEOF,
	}

	assert.False(t, boshapi.IsOutcomeUnknown(cut))
	assert.False(t, boshapi.IsOutcomeUnknown(fmt.Errorf("uploading: %w", cut)))
}

func TestIsOutcomeUnknownForAGatewayAnswerToAMutation(t *testing.T) {
	t.Parallel()

	for status, want := range map[int]bool{
		http.StatusBadGateway:          true,
		http.StatusGatewayTimeout:      true,
		http.StatusServiceUnavailable:  false,
		http.StatusInternalServerError: false,
	} {
		mutation := &boshapi.APIError{StatusCode: status, Method: http.MethodPost, Path: deploymentsPath, Mutation: true}
		read := &boshapi.APIError{StatusCode: status, Method: http.MethodGet, Path: deploymentsPath}

		assert.Equal(t, want, boshapi.IsOutcomeUnknown(mutation), "mutation answered %d", status)
		assert.False(t, boshapi.IsOutcomeUnknown(read), "read answered %d", status)
	}
}

func TestDiffErrorUnwrapsToItsAPIErrorOnlyWhenThereIsOne(t *testing.T) {
	t.Parallel()

	api := &boshapi.APIError{StatusCode: http.StatusBadRequest, Method: http.MethodPost, Path: "/configs/diff"}
	from400 := &boshapi.DiffError{Target: "config", Message: "boom", Cause: api}
	from200 := &boshapi.DiffError{Target: "config", Message: "boom"}

	assert.Same(t, api, errors.Unwrap(from400))
	assert.NoError(t, errors.Unwrap(from200))

	var found *boshapi.APIError
	assert.False(t, errors.As(from200, &found))
}

func TestTransportErrorUnwrapsToItsCause(t *testing.T) {
	t.Parallel()

	err := &boshapi.TransportError{Method: http.MethodGet, Path: infoPath, Timeout: true, Err: context.DeadlineExceeded}

	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestTransportErrorSaysWhatToCheck(t *testing.T) {
	t.Parallel()

	sent := &boshapi.TransportError{
		Method: http.MethodPost, Path: deploymentsPath, ContextID: "ctx-9",
		Mutation: true, Sent: true, Attempts: 1, Err: io.EOF,
	}
	assert.Equal(t, "POST /deployments to the BOSH director got no answer (context ID ctx-9): EOF. "+
		"The request may have reached the director, so the director may have accepted it, and it was not resent. "+
		"Look for a director task with context ID ctx-9 before you send it again.", sent.Error())

	unsent := &boshapi.TransportError{
		Method: http.MethodGet, Path: infoPath, Attempts: 4, Err: errDialRefused,
	}
	assert.Equal(t, "GET /info to the BOSH director got no answer after 4 attempts: dial tcp: connection refused. "+
		"The request never reached the director. Check the director URL, that the director is running, "+
		"and the network path and TLS trust between this client and the director.", unsent.Error())

	timedOut := &boshapi.TransportError{
		Method: http.MethodGet, Path: infoPath, Sent: true, Timeout: true, Attempts: 1, Err: context.DeadlineExceeded,
	}
	assert.Contains(t, timedOut.Error(), "The director did not answer in time.")
	assert.Contains(t, timedOut.Error(), "overloaded or restarting")
}

func TestTransportErrorSaysTheCallerStoppedWaiting(t *testing.T) {
	t.Parallel()

	restarting := &boshapi.APIError{
		StatusCode: http.StatusServiceUnavailable, Method: http.MethodGet, Path: infoPath,
		Code: 100, Description: "director is restarting",
	}

	deadline := &boshapi.TransportError{
		Method: http.MethodGet, Path: infoPath, Sent: true, Attempts: 1,
		ContextErr: context.DeadlineExceeded, LastAnswer: restarting,
		Err: fmt.Errorf("Get \"https://director/info\": %w", context.DeadlineExceeded),
	}
	assert.Equal(t, "GET /info to the BOSH director got no answer: "+
		"Get \"https://director/info\": context deadline exceeded. "+
		"The director last answered HTTP 503 (code 100): director is restarting. "+
		"The caller stopped waiting when its context deadline passed, so the client gave up on the request. "+
		"If the deadline is too short for this call, give it a longer one, and check that the director "+
		"answers GET /info and is not overloaded or restarting.", deadline.Error())

	cancelled := &boshapi.TransportError{
		Method: http.MethodGet, Path: deploymentsPath, Attempts: 1,
		ContextErr: context.Canceled, Err: context.Canceled,
	}
	assert.Equal(t, "GET /deployments to the BOSH director got no answer: context canceled. "+
		"The caller stopped waiting when its context was cancelled, so the client gave up on the request "+
		"before it reached the director. Check what cancelled the context, such as a shutdown of the "+
		"calling process.", cancelled.Error())

	mutation := &boshapi.TransportError{
		Method: http.MethodPost, Path: deploymentsPath, Mutation: true, Sent: true, Attempts: 1,
		ContextErr: context.Canceled, Err: context.Canceled,
	}
	assert.Contains(t, mutation.Error(), "the director may have accepted it, and it was not resent")
	assert.NotContains(t, mutation.Error(), "stopped waiting")
}

func TestWithoutRetriesMarksTheContext(t *testing.T) {
	t.Parallel()

	assert.False(t, boshapi.RetriesDisabled(context.Background()))
	assert.True(t, boshapi.RetriesDisabled(boshapi.WithoutRetries(context.Background())))
}

func TestTaskWaitErrorDropsOnlyOneTrailingPeriodFromTheCause(t *testing.T) {
	t.Parallel()

	ended := &boshapi.TaskWaitError{TaskID: 7, LastState: "processing", Err: errors.New("lost the director..")}
	assert.Contains(t, ended.Error(), "because checking the task failed: lost the director.. The task was not cancelled")

	single := &boshapi.TaskWaitError{TaskID: 7, LastState: "processing", Err: errors.New("lost the director.")}
	assert.Contains(t, single.Error(), "because checking the task failed: lost the director. The task was not cancelled")

	spaced := &boshapi.TaskWaitError{TaskID: 7, LastState: "processing", Err: errors.New("lost the director ")}
	assert.Contains(t, spaced.Error(), "because checking the task failed: lost the director . The task was not cancelled")
}

func TestAPIErrorMessageHasNoDanglingPunctuation(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		err  boshapi.APIError
		want string
	}{
		"code and description": {
			err:  boshapi.APIError{StatusCode: 409, Method: "PUT", Path: "/deployments/x", Code: 40000, Description: "jobs are locked"},
			want: "BOSH director answered PUT /deployments/x with HTTP 409 (code 40000): jobs are locked",
		},
		"description without a code": {
			err:  boshapi.APIError{StatusCode: 502, Method: "GET", Path: "/info", Description: "bad gateway"},
			want: "BOSH director answered GET /info with HTTP 502: bad gateway",
		},
		"code without a description": {
			err:  boshapi.APIError{StatusCode: 404, Method: "GET", Path: "/tasks/9", Code: 10000},
			want: "BOSH director answered GET /tasks/9 with HTTP 404 (code 10000)",
		},
		"neither": {
			err:  boshapi.APIError{StatusCode: 401, Method: "GET", Path: "/deployments"},
			want: "BOSH director answered GET /deployments with HTTP 401",
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, test.err.Error())
		})
	}
}

func TestAPIErrorFromAnEmptyBodyHasNoTrailingColon(t *testing.T) {
	t.Parallel()

	err := directorAnswers(t, http.StatusUnauthorized, "")

	assert.Equal(t, "BOSH director answered GET /probe with HTTP 401", err.Error())
}
