package client_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestErrandsClient_List(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployments/cf/errands", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.Errand{
			{Name: "smoke-tests"},
		})
	})
	defer cleanup()

	ctx := context.Background()
	errands, err := client.Errands().List(ctx, "cf")
	require.NoError(t, err)
	require.Len(t, errands, 1)
	assert.Equal(t, "smoke-tests", errands[0].Name)
}

func TestErrandsClient_Run(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments/cf/errands/smoke-tests/runs", req.URL.Path)

		writeTaskRedirect(writer, 60)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Errands().Run(ctx, "cf", "smoke-tests", &boshapi.RunErrandOptions{})
	require.NoError(t, err)
	assert.Equal(t, 60, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestRunErrandSendsHyphenatedKeys(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)
		assert.JSONEq(t, `{"keep-alive":true,"when-changed":true,"instances":[]}`, string(body))

		writeTaskRedirect(writer, 61)
	})
	defer cleanup()

	task, err := client.Errands().Run(context.Background(), "cf", "smoke-tests", &boshapi.RunErrandOptions{
		KeepAlive:   true,
		WhenChanged: true,
	})
	require.NoError(t, err)
	assert.Equal(t, 61, task.ID)
}

func TestRunErrandSendsInstanceFilters(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)
		assert.JSONEq(t,
			`{"keep-alive":false,"when-changed":false,"instances":[{"group":"smoke-tests","id":"0"}]}`,
			string(body))

		writeTaskRedirect(writer, 62)
	})
	defer cleanup()

	task, err := client.Errands().Run(context.Background(), "cf", "smoke-tests", &boshapi.RunErrandOptions{
		Instances: []boshapi.ErrandInstance{{Group: "smoke-tests", ID: "0"}},
	})
	require.NoError(t, err)
	assert.Equal(t, 62, task.ID)
}

func TestRunErrandWithNilOptionsSendsAnObject(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)

		var decoded map[string]any

		assert.NoError(t, json.Unmarshal(body, &decoded), "body %q must be a JSON object", body)
		assert.JSONEq(t, `{"keep-alive":false,"when-changed":false,"instances":[]}`, string(body))

		writeTaskRedirect(writer, 63)
	})
	defer cleanup()

	task, err := client.Errands().Run(context.Background(), "cf", "smoke-tests", nil)
	require.NoError(t, err)
	assert.Equal(t, 63, task.ID)
}
