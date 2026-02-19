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

func TestCloudCheckClient_Scan(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/deployments/cf/scans", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.Task{ID: 101, State: "queued"})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := c.CloudCheck().Scan(ctx, "cf")
	require.NoError(t, err)
	assert.Equal(t, 101, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestCloudCheckClient_ListProblems(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/deployments/cf/problems", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]boshapi.Problem{
			{
				ID:          1,
				Type:        "unresponsive_agent",
				Description: "VM is unresponsive",
				Resolutions: []boshapi.Resolution{
					{
						Name: "Recreate VM",
						Plan: "recreate_vm",
					},
				},
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	problems, err := c.CloudCheck().ListProblems(ctx, "cf")
	require.NoError(t, err)
	require.Len(t, problems, 1)
	assert.Equal(t, 1, problems[0].ID)
	assert.Equal(t, "unresponsive_agent", problems[0].Type)
	assert.Equal(t, "VM is unresponsive", problems[0].Description)
	require.Len(t, problems[0].Resolutions, 1)
	assert.Equal(t, "Recreate VM", problems[0].Resolutions[0].Name)
	assert.Equal(t, "recreate_vm", problems[0].Resolutions[0].Plan)
}

func TestCloudCheckClient_ResolveProblems(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPut, r.Method)
		assert.Equal(t, "/deployments/cf/problems", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.Task{ID: 102, State: "queued"})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := c.CloudCheck().ResolveProblems(ctx, "cf", &boshapi.ResolveProblemsRequest{
		Resolutions: map[string]string{"1": "recreate_vm"},
	})
	require.NoError(t, err)
	assert.Equal(t, 102, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestCloudCheckClient_ScanAndFix(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPut, r.Method)
		assert.Equal(t, "/deployments/cf/scan_and_fix", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.Task{ID: 103, State: "queued"})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := c.CloudCheck().ScanAndFix(ctx, "cf", &boshapi.ScanAndFixRequest{
		Jobs: []boshapi.ScanAndFixJob{
			{Name: "web", Indices: []int{0}},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, 103, task.ID)
	assert.Equal(t, "queued", task.State)
}
