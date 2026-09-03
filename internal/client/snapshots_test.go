package client_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSnapshotsClient_List(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/deployments/cf/snapshots", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]boshapi.Snapshot{
			{
				Job:   "web",
				UUID:  "snap-1",
				CID:   "cid-1",
				Clean: true,
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	snapshots, err := c.Snapshots().List(ctx, "cf")
	require.NoError(t, err)
	require.Len(t, snapshots, 1)
	assert.Equal(t, "web", snapshots[0].Job)
	assert.Equal(t, "snap-1", snapshots[0].UUID)
	assert.Equal(t, "cid-1", snapshots[0].CID)
	assert.True(t, snapshots[0].Clean)
}

func TestSnapshotsClient_ListForInstance(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0/snapshots", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]boshapi.Snapshot{
			{
				Job:   "web",
				UUID:  "snap-1",
				CID:   "cid-1",
				Clean: true,
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	snapshots, err := c.Snapshots().ListForInstance(ctx, "cf", "web", 0)
	require.NoError(t, err)
	require.Len(t, snapshots, 1)
	assert.Equal(t, "web", snapshots[0].Job)
}

func TestSnapshotsClient_ListForInstance_EscapesSegments(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/deployments/a%2Fb%20c/jobs/a%2Fb%20c/42/snapshots", req.URL.EscapedPath())

		writer.Header().Set("Content-Type", "application/json")
		assert.NoError(t, json.NewEncoder(writer).Encode([]boshapi.Snapshot{
			{
				Job:   "web",
				UUID:  "snap-1",
				CID:   "cid-1",
				Clean: true,
			},
		}))
	})
	defer cleanup()

	ctx := context.Background()
	snapshots, err := client.Snapshots().ListForInstance(ctx, "a/b c", "a/b c", 42)
	require.NoError(t, err)
	require.Len(t, snapshots, 1)
	assert.Equal(t, "web", snapshots[0].Job)
}

func TestSnapshotsClient_Create(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/deployments/cf/snapshots", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.Task{ID: 301, State: "queued"})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := c.Snapshots().Create(ctx, "cf")
	require.NoError(t, err)
	assert.Equal(t, 301, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestSnapshotsClient_CreateForInstance(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/uuid-1/snapshots", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.Task{ID: 302, State: "queued"})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := c.Snapshots().CreateForInstance(ctx, "cf", "web", "uuid-1")
	require.NoError(t, err)
	assert.Equal(t, 302, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestSnapshotsClient_DeleteAll(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/deployments/cf/snapshots", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.Task{ID: 303, State: "queued"})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := c.Snapshots().DeleteAll(ctx, "cf")
	require.NoError(t, err)
	assert.Equal(t, 303, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestSnapshotsClient_Delete(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/deployments/cf/snapshots/cid-1", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.Task{ID: 304, State: "queued"})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := c.Snapshots().Delete(ctx, "cf", "cid-1")
	require.NoError(t, err)
	assert.Equal(t, 304, task.ID)
	assert.Equal(t, "queued", task.State)
}
