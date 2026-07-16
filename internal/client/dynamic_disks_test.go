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

func TestDynamicDisksClient_Provide(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/dynamic_disks/provide", r.URL.Path)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

		var body map[string]interface{}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "instance-uuid-1", body["instance_id"])
		assert.Equal(t, "my-disk", body["disk_name"])
		assert.Equal(t, "fast-disks", body["disk_pool_name"])
		assert.InDelta(t, 1024, body["disk_size"], 0)
		assert.Equal(t, map[string]interface{}{"purpose": "cache"}, body["metadata"])

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    201,
			State: "queued",
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.DynamicDisks().Provide(ctx, &boshapi.ProvideDynamicDiskRequest{
		InstanceID:   "instance-uuid-1",
		DiskName:     "my-disk",
		DiskPoolName: "fast-disks",
		DiskSize:     1024,
		Metadata:     map[string]interface{}{"purpose": "cache"},
	})
	require.NoError(t, err)
	assert.Equal(t, 201, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestDynamicDisksClient_ProvideViaTaskRedirect(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/dynamic_disks/provide", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/tasks/202")
		w.WriteHeader(http.StatusFound)
	})
	mux.HandleFunc("/tasks/202", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    202,
			State: "queued",
		})
	})

	client, cleanup := setupTestClient(t, mux.ServeHTTP)
	defer cleanup()

	ctx := context.Background()
	task, err := client.DynamicDisks().Provide(ctx, &boshapi.ProvideDynamicDiskRequest{
		InstanceID:   "instance-uuid-1",
		DiskName:     "my-disk",
		DiskPoolName: "fast-disks",
		DiskSize:     1024,
	})
	require.NoError(t, err)
	assert.Equal(t, 202, task.ID)
}

func TestDynamicDisksClient_Detach(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/dynamic_disks/my-disk/detach", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    203,
			State: "queued",
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.DynamicDisks().Detach(ctx, "my-disk")
	require.NoError(t, err)
	assert.Equal(t, 203, task.ID)
}

func TestDynamicDisksClient_Delete(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/dynamic_disks/my-disk", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    204,
			State: "queued",
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.DynamicDisks().Delete(ctx, "my-disk")
	require.NoError(t, err)
	assert.Equal(t, 204, task.ID)
}

func TestDynamicDisksClient_ProvideValidation(t *testing.T) {
	t.Parallel()

	valid := func() *boshapi.ProvideDynamicDiskRequest {
		return &boshapi.ProvideDynamicDiskRequest{
			InstanceID:   "instance-uuid-1",
			DiskName:     "my-disk",
			DiskPoolName: "fast-disks",
			DiskSize:     1024,
		}
	}

	cases := []struct {
		name    string
		mutate  func(*boshapi.ProvideDynamicDiskRequest) *boshapi.ProvideDynamicDiskRequest
		wantErr error
	}{
		{
			name: "nil request",
			mutate: func(*boshapi.ProvideDynamicDiskRequest) *boshapi.ProvideDynamicDiskRequest {
				return nil
			},
			wantErr: boshapi.ErrProvideRequestRequired,
		},
		{
			name: "empty instance ID",
			mutate: func(r *boshapi.ProvideDynamicDiskRequest) *boshapi.ProvideDynamicDiskRequest {
				r.InstanceID = ""
				return r
			},
			wantErr: boshapi.ErrInstanceIDRequired,
		},
		{
			name: "empty disk name",
			mutate: func(r *boshapi.ProvideDynamicDiskRequest) *boshapi.ProvideDynamicDiskRequest {
				r.DiskName = ""
				return r
			},
			wantErr: boshapi.ErrDiskNameRequired,
		},
		{
			name: "empty disk pool name",
			mutate: func(r *boshapi.ProvideDynamicDiskRequest) *boshapi.ProvideDynamicDiskRequest {
				r.DiskPoolName = ""
				return r
			},
			wantErr: boshapi.ErrDiskPoolNameRequired,
		},
		{
			name: "zero disk size",
			mutate: func(r *boshapi.ProvideDynamicDiskRequest) *boshapi.ProvideDynamicDiskRequest {
				r.DiskSize = 0
				return r
			},
			wantErr: boshapi.ErrDiskSizeInvalid,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				t.Error("no request should be sent when client-side validation fails")
			})
			defer cleanup()

			ctx := context.Background()
			_, err := client.DynamicDisks().Provide(ctx, tc.mutate(valid()))
			require.Error(t, err)
			assert.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func TestDynamicDisksClient_DetachRequiresDiskName(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("no request should be sent when client-side validation fails")
	})
	defer cleanup()

	ctx := context.Background()
	_, err := client.DynamicDisks().Detach(ctx, "")
	require.Error(t, err)
	assert.ErrorIs(t, err, boshapi.ErrDiskNameRequired)
}

func TestDynamicDisksClient_DeleteRequiresDiskName(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("no request should be sent when client-side validation fails")
	})
	defer cleanup()

	ctx := context.Background()
	_, err := client.DynamicDisks().Delete(ctx, "")
	require.Error(t, err)
	assert.ErrorIs(t, err, boshapi.ErrDiskNameRequired)
}
