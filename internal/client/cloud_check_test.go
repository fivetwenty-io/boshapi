package client_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCloudCheckClient_Scan(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments/cf/scans", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.Task{ID: 101, State: taskStateQueued})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.CloudCheck().Scan(ctx, "cf")
	require.NoError(t, err)
	assert.Equal(t, 101, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestCloudCheckClient_ListProblems(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployments/cf/problems", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.Problem{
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
	problems, err := client.CloudCheck().ListProblems(ctx, "cf")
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

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/deployments/cf/problems", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.Task{ID: 102, State: taskStateQueued})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.CloudCheck().ResolveProblems(ctx, "cf", &boshapi.ResolveProblemsRequest{
		Resolutions: map[string]string{"1": "recreate_vm"},
	})
	require.NoError(t, err)
	assert.Equal(t, 102, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestCloudCheckClient_ScanAndFix(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/deployments/cf/scan_and_fix", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.Task{ID: 103, State: taskStateQueued})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.CloudCheck().ScanAndFix(ctx, "cf", &boshapi.ScanAndFixRequest{
		Jobs: []boshapi.ScanAndFixJob{
			{Name: testJobWeb, Indices: []int{0}},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, 103, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}
