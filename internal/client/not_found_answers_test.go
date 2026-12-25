package client_test

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// answerPlain answers every request with status and body, as the director does
// from a not_found block.
func answerPlain(t *testing.T, status int, body string) http.HandlerFunc {
	t.Helper()

	return func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(status)
		writeString(t, writer, body)
	}
}

func requireAPIStatus(t *testing.T, err error, status int) {
	t.Helper()

	var apiErr *boshapi.APIError

	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, status, apiErr.StatusCode)
}

func TestDeleteByTypeAndNameReportsAMissingConfig(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, answerPlain(t, http.StatusNotFound, "Endpoint '/configs' not found."))
	defer cleanup()

	err := client.Configs().DeleteByTypeAndName(context.Background(), testConfigTypeCloud, testConfigDefault)

	assert.True(t, boshapi.IsNotFound(err), "IsNotFound: %v", err)
	assert.False(t, boshapi.IsRouteNotFound(err), "IsRouteNotFound: %v", err)

	var notFound *boshapi.ConfigNotFoundError

	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, testConfigTypeCloud, notFound.Type)
	assert.Equal(t, testConfigDefault, notFound.Name)
	assert.Empty(t, notFound.ID)
	assert.Equal(t, http.MethodDelete, notFound.Method)
	assert.Contains(t, err.Error(), testConfigTypeCloud)
	assert.Contains(t, err.Error(), testConfigDefault)
	requireAPIStatus(t, err, http.StatusNotFound)
}

func TestDeleteByTypeAndNameKeepsOtherFailuresAsAPIErrors(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, answerPlain(t, http.StatusForbidden, "no"))
	defer cleanup()

	err := client.Configs().DeleteByTypeAndName(context.Background(), testConfigTypeCloud, testConfigDefault)

	require.NotErrorIs(t, err, boshapi.ErrNotFound)
	requireAPIStatus(t, err, http.StatusForbidden)
}

func TestEventsGetReportsAMissingEvent(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, answerPlain(t, http.StatusNotFound, "Event not found"))
	defer cleanup()

	_, err := client.Events().Get(context.Background(), "99")

	assert.True(t, boshapi.IsNotFound(err), "IsNotFound: %v", err)
	assert.False(t, boshapi.IsRouteNotFound(err), "IsRouteNotFound: %v", err)

	var notFound *boshapi.EventNotFoundError

	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, "99", notFound.ID)
	requireAPIStatus(t, err, http.StatusNotFound)
}

func TestEventsGetKeepsAnotherNotFoundAsARouteError(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, answerPlain(t, http.StatusNotFound, "Endpoint '/events/99' not found."))
	defer cleanup()

	_, err := client.Events().Get(context.Background(), "99")

	assert.False(t, boshapi.IsNotFound(err))
	assert.True(t, boshapi.IsRouteNotFound(err))
}

func TestEventsGetRefusesAnIDThatIsNotADecimalInteger(t *testing.T) {
	t.Parallel()

	var requests atomic.Int32

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		writeJSON(t, writer, boshapi.Event{ID: "12"})
	})
	defer cleanup()

	for _, id := range []string{"12abc", "-1", " 1", "1.5", "abc"} {
		_, err := client.Events().Get(context.Background(), id)
		require.ErrorIs(t, err, boshapi.ErrEventIDInvalid, "id %q", id)
	}

	assert.EqualValues(t, 0, requests.Load(), "a request was sent")
}

func TestInstanceNotFoundKeepsTheDirectorsAnswer(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t,
		answerPlain(t, http.StatusNotFound, `{"code":70001,"description":"Instance 'web/9' doesn't exist"}`))
	defer cleanup()

	_, err := client.Instances().Get(context.Background(), "cf", testJobWeb, "9")

	assert.True(t, boshapi.IsNotFound(err))
	assert.False(t, boshapi.IsRouteNotFound(err))
	requireAPIStatus(t, err, http.StatusNotFound)
}

func TestReleaseJobNotFoundKeepsTheDirectorsAnswer(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, answerPlain(t, http.StatusNotFound, "Endpoint '/jobs' not found."))
	defer cleanup()

	_, err := client.Releases().GetJob(context.Background(), "nats", testJobWeb, testCommitHash)

	assert.True(t, boshapi.IsNotFound(err))
	assert.False(t, boshapi.IsRouteNotFound(err))
	requireAPIStatus(t, err, http.StatusNotFound)
}
