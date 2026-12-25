package client_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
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

		writeTaskRedirect(writer, 201)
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
		assert.Equal(t, "/disks/disk-123/attachments", req.URL.Path)

		query := req.URL.Query()
		assert.Equal(t, "cf", query.Get("deployment"))
		assert.Equal(t, "diego-cell", query.Get("job"))
		assert.Equal(t, "abc-def", query.Get("instance_id"))
		assert.Equal(t, "copy", query.Get("disk_properties"))

		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)
		assert.Empty(t, body)

		writeTaskRedirect(writer, 202)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Disks().AttachDisk(ctx, &boshapi.AttachDiskOptions{
		Deployment:     "cf",
		Job:            "diego-cell",
		InstanceID:     "abc-def",
		DiskCID:        "disk-123",
		DiskProperties: "copy",
	})
	require.NoError(t, err)
	assert.Equal(t, 202, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestDisksClient_AttachDisk_OmitsEmptyDiskProperties(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/disks/disk-123/attachments", req.URL.Path)
		assert.False(t, req.URL.Query().Has("disk_properties"))

		writeTaskRedirect(writer, 203)
	})
	defer cleanup()

	_, err := client.Disks().AttachDisk(context.Background(), &boshapi.AttachDiskOptions{
		Deployment: "cf",
		Job:        "diego-cell",
		InstanceID: "abc-def",
		DiskCID:    "disk-123",
	})
	require.NoError(t, err)
}

func TestDisksClient_AttachDisk_RefusesIncompleteOptions(t *testing.T) {
	t.Parallel()

	full := func() boshapi.AttachDiskOptions {
		return boshapi.AttachDiskOptions{Deployment: "cf", Job: "diego-cell", InstanceID: "abc-def", DiskCID: "disk-123"}
	}

	cases := map[string]func() *boshapi.AttachDiskOptions{
		"nil options": func() *boshapi.AttachDiskOptions { return nil },
		"no disk CID": func() *boshapi.AttachDiskOptions {
			o := full()
			o.DiskCID = ""

			return &o
		},
		"no deployment": func() *boshapi.AttachDiskOptions {
			o := full()
			o.Deployment = ""

			return &o
		},
		"no job": func() *boshapi.AttachDiskOptions {
			o := full()
			o.Job = ""

			return &o
		},
		"no instance ID": func() *boshapi.AttachDiskOptions {
			o := full()
			o.InstanceID = ""

			return &o
		},
	}

	for name, build := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var requests atomic.Int32

			client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
				requests.Add(1)
				writeTaskRedirect(writer, 205)
			})
			defer cleanup()

			task, err := client.Disks().AttachDisk(context.Background(), build())
			require.ErrorIs(t, err, boshapi.ErrAttachDiskOptionsInvalid)
			assert.Nil(t, task)
			assert.EqualValues(t, 0, requests.Load())
		})
	}
}

func TestDisksClient_AttachDisk_EscapesDiskCID(t *testing.T) {
	t.Parallel()

	var gotURI string

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		gotURI = req.RequestURI

		writeTaskRedirect(writer, 204)
	})
	defer cleanup()

	_, err := client.Disks().AttachDisk(context.Background(), &boshapi.AttachDiskOptions{
		Deployment: "cf",
		Job:        "diego-cell",
		InstanceID: "abc-def",
		DiskCID:    "a/b c?d",
	})
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(gotURI, "/disks/a%2Fb%20c%3Fd/attachments?"), gotURI)
}
