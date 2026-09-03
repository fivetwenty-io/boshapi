package client_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStemcellsClient_List(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/stemcells", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.Stemcell{
			{
				Name:            "bosh-warden-boshlite-ubuntu-jammy-go_agent",
				OperatingSystem: "ubuntu-jammy",
				Version:         "1.100",
				CID:             "sc-123",
				IsInUse:         true,
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	stemcells, err := client.Stemcells().List(ctx)
	require.NoError(t, err)
	require.Len(t, stemcells, 1)

	assert.Equal(t, "bosh-warden-boshlite-ubuntu-jammy-go_agent", stemcells[0].Name)
	assert.Equal(t, "ubuntu-jammy", stemcells[0].OperatingSystem)
	assert.Equal(t, "1.100", stemcells[0].Version)
	assert.Equal(t, "sc-123", stemcells[0].CID)
	assert.True(t, stemcells[0].IsInUse)
}

func TestStemcellsClient_Upload(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/stemcells", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.Task{
			ID:    50,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Stemcells().Upload(ctx, &boshapi.UploadStemcellOptions{
		URL: "https://example.com/stemcell.tgz",
	})
	require.NoError(t, err)

	assert.Equal(t, 50, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestStemcellsClient_Delete(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)
		assert.Equal(t, "/stemcells/ubuntu/1.100", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.Task{
			ID:    51,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Stemcells().Delete(ctx, "ubuntu", "1.100", nil)
	require.NoError(t, err)

	assert.Equal(t, 51, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestStemcellUploadsClient_CheckUploadNeeded(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/stemcell_uploads", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.StemcellUploadNeeded{
			Needed: true,
		})
	})
	defer cleanup()

	ctx := context.Background()
	needed, err := client.StemcellUploads().CheckUploadNeeded(ctx,
		"bosh-warden-boshlite-ubuntu-jammy-go_agent",
		"1.100",
	)
	require.NoError(t, err)

	assert.True(t, needed)
}
