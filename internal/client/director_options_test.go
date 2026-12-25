package client_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// queryOf runs call against a director that answers with a task and returns
// the query the director received.
func queryOf(t *testing.T, call func(c boshapi.DeploymentsClient) error) url.Values {
	t.Helper()

	var query url.Values

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		query = req.URL.Query()
		writeTaskRedirect(writer, 1)
	})
	defer cleanup()

	require.NoError(t, call(client.Deployments()))

	return query
}

func TestDeploySendsTheContextOfADiff(t *testing.T) {
	t.Parallel()

	var diff boshapi.DeploymentDiff

	require.NoError(t, json.Unmarshal(
		[]byte(`{"context":{"cloud_config_ids":[3],"runtime_config_ids":[7,9]},"diff":[]}`), &diff))

	query := queryOf(t, func(c boshapi.DeploymentsClient) error {
		_, err := c.Deploy(context.Background(), testManifestCF, &boshapi.DeployOptions{Context: &diff.Context})

		return err
	})

	assert.JSONEq(t, `{"cloud_config_ids":[3],"runtime_config_ids":[7,9]}`, query.Get("context"))
}

func TestDeploySendsNoContextThatHasNoEntries(t *testing.T) {
	t.Parallel()

	var none map[string]interface{}

	for name, opts := range map[string]*boshapi.DeployOptions{
		"nil pointer": {},
		"nil map":     {Context: &none},
		"empty map":   {Context: &map[string]interface{}{}},
	} {
		query := queryOf(t, func(c boshapi.DeploymentsClient) error {
			_, err := c.Deploy(context.Background(), testManifestCF, opts)

			return err
		})

		assert.False(t, query.Has("context"), name)
	}
}

func TestDeleteDeploymentCanKeepSnapshots(t *testing.T) {
	t.Parallel()

	query := queryOf(t, func(c boshapi.DeploymentsClient) error {
		_, err := c.Delete(context.Background(), "cf", &boshapi.DeleteDeploymentOptions{KeepSnapshots: true})

		return err
	})

	assert.Equal(t, url.Values{"keep_snapshots": {"true"}}, query)
}

func TestDeploymentListCanExcludeTheLock(t *testing.T) {
	t.Parallel()

	assert.Equal(t, url.Values{"exclude_lock": {"true"}},
		(&boshapi.DeploymentListOptions{ExcludeLock: true}).ToValues())
}

func TestLinkConsumersCarryOptionalAndDefinition(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, answerPlain(t, http.StatusOK,
		`[{"id":"1","name":"db","optional":true,"deployment":"cf","owner_object":{"name":"web","type":"job"},`+
			`"link_consumer_definition":{"name":"database","type":"mysql"}}]`))
	defer cleanup()

	consumers, err := client.LinkConsumers().List(context.Background(), "cf")
	require.NoError(t, err)
	require.Len(t, consumers, 1)
	assert.True(t, consumers[0].Optional)
	assert.Equal(t, boshapi.LinkConsumerDefinition{Name: "database", Type: "mysql"},
		consumers[0].LinkConsumerDefinition)
}

func TestConfigCreateSendsTheExpectedLatestID(t *testing.T) {
	t.Parallel()

	var body map[string]any

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.NoError(t, json.NewDecoder(req.Body).Decode(&body))
		writer.WriteHeader(http.StatusCreated)
		writeJSON(t, writer, boshapi.ConfigEntry{ID: "6"})
	})
	defer cleanup()

	_, err := client.Configs().Create(context.Background(), &boshapi.CreateConfigRequest{
		Name: testConfigDefault, Type: testConfigTypeCloud, Content: testConfigContentValue, ExpectedLatestID: "5",
	})
	require.NoError(t, err)
	assert.Equal(t, "5", body["expected_latest_id"])

	// The director compares any value it is sent, even an empty one, so a
	// create without the ID must leave the key out.
	body = nil

	_, err = client.Configs().Create(context.Background(), &boshapi.CreateConfigRequest{
		Name: testConfigDefault, Type: testConfigTypeCloud, Content: testConfigContentValue,
	})
	require.NoError(t, err)
	assert.NotContains(t, body, "expected_latest_id")
}

func TestConfigCreateReportsALostUpdate(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, answerPlain(t, http.StatusPreconditionFailed,
		`{"latest_id":"6","expected_latest_id":"5","description":"Latest Id: '6' does not match expected latest id"}`))
	defer cleanup()

	_, err := client.Configs().Create(context.Background(), &boshapi.CreateConfigRequest{
		Name: testConfigDefault, Type: testConfigTypeCloud, Content: testConfigContentValue, ExpectedLatestID: "5",
	})

	var conflict *boshapi.ConfigConflictError

	require.ErrorAs(t, err, &conflict)
	assert.Equal(t, "6", conflict.LatestID)
	assert.Equal(t, "5", conflict.ExpectedLatestID)
	assert.Equal(t, testConfigTypeCloud, conflict.Type)
	assert.Equal(t, testConfigDefault, conflict.Name)
	assert.False(t, boshapi.IsOutcomeUnknown(err))
	requireAPIStatus(t, err, http.StatusPreconditionFailed)
}

func TestConfigCreateKeepsAnotherPreconditionFailureAsAnAPIError(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, answerPlain(t, http.StatusPreconditionFailed, "a proxy said no"))
	defer cleanup()

	_, err := client.Configs().Create(context.Background(), &boshapi.CreateConfigRequest{})

	var conflict *boshapi.ConfigConflictError

	assert.NotErrorAs(t, err, &conflict)
	requireAPIStatus(t, err, http.StatusPreconditionFailed)
}

func TestPollUntilCompleteStopsOnATaskWithNoState(t *testing.T) {
	t.Parallel()

	for name, body := range map[string]string{"null": "null", "empty object": "{}"} {
		var requests atomic.Int32

		client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
			requests.Add(1)
			writeString(t, writer, body)
		})

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)

		_, err := client.Tasks().PollUntilComplete(ctx, 7, &boshapi.PollOptions{Interval: time.Millisecond})

		var waitErr *boshapi.TaskWaitError

		require.ErrorAs(t, err, &waitErr, name)
		require.ErrorIs(t, err, boshapi.ErrTaskStateMissing, name)
		assert.Equal(t, 7, waitErr.TaskID, name)
		assert.EqualValues(t, 1, requests.Load(), name)

		cancel()
		cleanup()
	}
}
