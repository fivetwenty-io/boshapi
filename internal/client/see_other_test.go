package client_test

import (
	"context"
	"net/http"
	"strconv"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// seeOtherDirector answers the way a director 283.1.11 does, with a 303 to
// /tasks/<id> for POST /deployments and for PUT /deployments/<d>/jobs/*, and
// fails the test on any other request, such as a follow-up GET for the task.
func seeOtherDirector(t *testing.T) http.HandlerFunc {
	t.Helper()

	return func(writer http.ResponseWriter, req *http.Request) {
		switch {
		case req.Method == http.MethodPost && req.URL.Path == "/deployments":
			writeTaskRedirectWithStatus(writer, http.StatusSeeOther, 167614)
		case req.Method == http.MethodPut && req.URL.Path == "/deployments/cf/jobs/*":
			writeTaskRedirectWithStatus(writer, http.StatusSeeOther, 167627)
		default:
			t.Errorf("unexpected request %s %s: the task ID comes from Location", req.Method, req.URL.Path)
			writer.WriteHeader(http.StatusInternalServerError)
		}
	}
}

func TestDeployReadsTheTaskFromA303(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, seeOtherDirector(t))
	defer cleanup()

	task, err := client.Deployments().Deploy(context.Background(), "name: cf", nil)
	require.NoError(t, err)
	assert.Equal(t, 167614, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestJobStateChangeReadsTheTaskFromA303(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, seeOtherDirector(t))
	defer cleanup()

	task, err := client.Instances().UpdateJobState(context.Background(), "cf", "*", &boshapi.UpdateStateOptions{NewState: "started"})
	require.NoError(t, err)
	assert.Equal(t, 167627, task.ID)
}

func TestDeployStillRefusesRedirectsThatAreNotTaskRedirects(t *testing.T) {
	t.Parallel()

	for _, status := range []int{http.StatusMovedPermanently, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			t.Parallel()

			client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
				writeTaskRedirectWithStatus(writer, status, 42)
			})
			defer cleanup()

			_, err := client.Deployments().Deploy(context.Background(), "name: cf", nil)

			var redirectErr *boshapi.RedirectError
			require.ErrorAs(t, err, &redirectErr)
			assert.Equal(t, status, redirectErr.Status)
			assert.True(t, boshapi.IsOutcomeUnknown(err))
		})
	}
}
