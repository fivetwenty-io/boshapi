package client_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSnapshotsClient_List(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployments/cf/snapshots", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.Snapshot{
			{
				Job:   testJobWeb,
				UUID:  testSnapshotUUID,
				CID:   testDiskCID,
				Clean: true,
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	snapshots, err := client.Snapshots().List(ctx, "cf")
	require.NoError(t, err)
	require.Len(t, snapshots, 1)
	assert.Equal(t, testJobWeb, snapshots[0].Job)
	assert.Equal(t, testSnapshotUUID, snapshots[0].UUID)
	assert.Equal(t, testDiskCID, snapshots[0].CID)
	assert.True(t, snapshots[0].Clean)
}

func TestSnapshotsClient_ListForInstance(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/0/snapshots", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.Snapshot{
			{
				Job:   testJobWeb,
				UUID:  testSnapshotUUID,
				CID:   testDiskCID,
				Clean: true,
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	snapshots, err := client.Snapshots().ListForInstance(ctx, "cf", testJobWeb, 0)
	require.NoError(t, err)
	require.Len(t, snapshots, 1)
	assert.Equal(t, testJobWeb, snapshots[0].Job)
}

func TestSnapshotsClient_ListForInstance_EscapesSegments(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/deployments/a%2Fb%20c/jobs/a%2Fb%20c/42/snapshots", req.URL.EscapedPath())

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.Snapshot{
			{
				Job:   testJobWeb,
				UUID:  testSnapshotUUID,
				CID:   testDiskCID,
				Clean: true,
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	snapshots, err := client.Snapshots().ListForInstance(ctx, "a/b c", "a/b c", 42)
	require.NoError(t, err)
	require.Len(t, snapshots, 1)
	assert.Equal(t, testJobWeb, snapshots[0].Job)
}

func TestSnapshotsClient_Create(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments/cf/snapshots", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.Task{ID: 301, State: taskStateQueued})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Snapshots().Create(ctx, "cf")
	require.NoError(t, err)
	assert.Equal(t, 301, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestSnapshotsClient_CreateForInstance(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments/cf/jobs/web/uuid-1/snapshots", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.Task{ID: 302, State: taskStateQueued})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Snapshots().CreateForInstance(ctx, "cf", testJobWeb, "uuid-1")
	require.NoError(t, err)
	assert.Equal(t, 302, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestSnapshotsClient_DeleteAll(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)
		assert.Equal(t, "/deployments/cf/snapshots", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.Task{ID: 303, State: taskStateQueued})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Snapshots().DeleteAll(ctx, "cf")
	require.NoError(t, err)
	assert.Equal(t, 303, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestSnapshotsClient_Delete(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)
		assert.Equal(t, "/deployments/cf/snapshots/cid-1", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.Task{ID: 304, State: taskStateQueued})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Snapshots().Delete(ctx, "cf", testDiskCID)
	require.NoError(t, err)
	assert.Equal(t, 304, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}
