package client_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/fivetwenty-io/boshapi/v1/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestErrandsClient_List(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/deployments/cf/errands", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]boshapi.Errand{
			{Name: "smoke-tests"},
		})
	})
	defer cleanup()

	ctx := context.Background()
	errands, err := c.Errands().List(ctx, "cf")
	require.NoError(t, err)
	require.Len(t, errands, 1)
	assert.Equal(t, "smoke-tests", errands[0].Name)
}

func TestErrandsClient_Run(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/deployments/cf/errands/smoke-tests/runs", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.Task{ID: 60, State: "queued"})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := c.Errands().Run(ctx, "cf", "smoke-tests", &boshapi.RunErrandOptions{})
	require.NoError(t, err)
	assert.Equal(t, 60, task.ID)
	assert.Equal(t, "queued", task.State)
}
