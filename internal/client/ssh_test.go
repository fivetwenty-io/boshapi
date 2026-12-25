package client_test

import (
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSSHClient_Setup(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments/cf/ssh", req.URL.Path)

		writeTaskRedirect(writer, 601)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.SSHClient().Setup(ctx, "cf", &boshapi.SSHRequest{})
	require.NoError(t, err)
	assert.Equal(t, 601, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestSSHCleanupSendsUserRegex(t *testing.T) {
	t.Parallel()

	var body string

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments/cf/ssh", req.URL.Path)

		raw, err := io.ReadAll(req.Body)
		assert.NoError(t, err)

		body = string(raw)

		writeTaskRedirect(writer, 602)
	})
	defer cleanup()

	task, err := client.SSHClient().Cleanup(context.Background(), "cf", &boshapi.SSHRequest{
		Command:        "cleanup",
		DeploymentName: "cf",
		Target:         boshapi.SSHTarget{Job: testJobWeb, IDs: []string{"abc"}},
		Params:         boshapi.SSHParams{UserRegex: "^bosh_ops"},
	})
	require.NoError(t, err)
	assert.Equal(t, 602, task.ID)
	assert.JSONEq(t,
		`{"command":"cleanup","deployment_name":"cf","target":{"job":"web","ids":["abc"]},"params":{"user_regex":"^bosh_ops"}}`,
		body)
}

func TestSSHTargetOmitsAnEmptyJobAndAlwaysSendsIDs(t *testing.T) {
	t.Parallel()

	var body string

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		raw, err := io.ReadAll(req.Body)
		assert.NoError(t, err)

		body = string(raw)

		writeTaskRedirect(writer, 603)
	})
	defer cleanup()

	_, err := client.SSHClient().Setup(context.Background(), "cf", &boshapi.SSHRequest{
		Command:        "setup",
		DeploymentName: "cf",
		Params:         boshapi.SSHParams{User: "bosh_ops", PublicKey: "ssh-rsa AAAA"},
	})
	require.NoError(t, err)
	assert.JSONEq(t,
		`{"command":"setup","deployment_name":"cf","target":{"ids":[]},"params":{"user":"bosh_ops","public_key":"ssh-rsa AAAA"}}`,
		body, "an empty job is left out and a nil IDs list goes out as an empty array")
}

func TestParseSSHResultsReadsGatewayFields(t *testing.T) {
	t.Parallel()

	output := `[{"status":"success","ip":"10.0.0.5","host_public_key":"ssh-rsa KEY","job":"web","index":2,` +
		`"id":"uuid-1","gateway_user":"vcap","gateway_host":"gw.example.com"}]` + "\n"

	results, err := boshapi.ParseSSHResults(output)
	require.NoError(t, err)
	require.Len(t, results, 1)

	require.NotNil(t, results[0].Index)
	assert.Equal(t, 2, *results[0].Index)
	assert.Equal(t, "success", results[0].Status)
	assert.Equal(t, "10.0.0.5", results[0].IP)
	assert.Equal(t, "ssh-rsa KEY", results[0].HostPublicKey)
	assert.Equal(t, "web", results[0].Job)
	assert.Equal(t, "uuid-1", results[0].ID)
	assert.Equal(t, "vcap", results[0].GatewayUser)
	assert.Equal(t, "gw.example.com", results[0].GatewayHost)
}

func TestParseSSHResultsAllowsANullIndex(t *testing.T) {
	t.Parallel()

	results, err := boshapi.ParseSSHResults(`[{"status":"success","job":"web","index":null,"id":"uuid-1"}]`)
	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Nil(t, results[0].Index)
	assert.Equal(t, "uuid-1", results[0].ID)
}

func TestParseSSHResultsRejectsUnreadableOutput(t *testing.T) {
	t.Parallel()

	for name, output := range map[string]string{
		"empty":         "",
		"blank":         " \n",
		"not json":      "Task 5 done",
		"object":        `{"status":"success"}`,
		"trailing data": `[] []`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			results, err := boshapi.ParseSSHResults(output)
			require.Error(t, err)
			assert.Nil(t, results)
			assert.Contains(t, err.Error(), "SSH")
		})
	}
}
