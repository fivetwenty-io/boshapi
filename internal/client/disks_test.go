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

func TestDisksClient_ListOrphanDisks(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/orphan_disks", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]boshapi.OrphanDisk{
			{
				DiskCID:        "disk-123",
				Size:           10240,
				DeploymentName: "cf",
				OrphanedAt:     "2024-01-01",
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	disks, err := c.Disks().ListOrphanDisks(ctx)
	require.NoError(t, err)
	require.Len(t, disks, 1)
	assert.Equal(t, "disk-123", disks[0].DiskCID)
	assert.Equal(t, int64(10240), disks[0].Size)
	assert.Equal(t, "cf", disks[0].DeploymentName)
	assert.Equal(t, "2024-01-01", disks[0].OrphanedAt)
}

func TestDisksClient_DeleteOrphanDisk(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/orphan_disks/disk-123", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.Task{ID: 201, State: "queued"})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := c.Disks().DeleteOrphanDisk(ctx, "disk-123")
	require.NoError(t, err)
	assert.Equal(t, 201, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestDisksClient_AttachDisk(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPut, r.Method)
		assert.Equal(t, "/disks", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.Task{ID: 202, State: "queued"})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := c.Disks().AttachDisk(ctx, &boshapi.AttachDiskOptions{})
	require.NoError(t, err)
	assert.Equal(t, 202, task.ID)
	assert.Equal(t, "queued", task.State)
}
