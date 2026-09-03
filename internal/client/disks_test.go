package client_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDisksClient_ListOrphanDisks(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/orphan_disks", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.OrphanDisk{
			{
				DiskCID:        "disk-123",
				Size:           10240,
				DeploymentName: "cf",
				OrphanedAt:     testDate,
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	disks, err := client.Disks().ListOrphanDisks(ctx)
	require.NoError(t, err)
	require.Len(t, disks, 1)
	assert.Equal(t, "disk-123", disks[0].DiskCID)
	assert.Equal(t, int64(10240), disks[0].Size)
	assert.Equal(t, "cf", disks[0].DeploymentName)
	assert.Equal(t, testDate, disks[0].OrphanedAt)
}

func TestDisksClient_DeleteOrphanDisk(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)
		assert.Equal(t, "/orphan_disks/disk-123", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.Task{ID: 201, State: taskStateQueued})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Disks().DeleteOrphanDisk(ctx, "disk-123")
	require.NoError(t, err)
	assert.Equal(t, 201, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestDisksClient_AttachDisk(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/disks", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.Task{ID: 202, State: taskStateQueued})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Disks().AttachDisk(ctx, &boshapi.AttachDiskOptions{})
	require.NoError(t, err)
	assert.Equal(t, 202, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}
