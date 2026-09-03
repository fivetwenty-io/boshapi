package client_test

import (
	"context"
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

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.Task{ID: 60, State: taskStateQueued})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Errands().Run(ctx, "cf", "smoke-tests", &boshapi.RunErrandOptions{})
	require.NoError(t, err)
	assert.Equal(t, 60, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}
