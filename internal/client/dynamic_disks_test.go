package client_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// dynamicDiskMetadataFixture returns the metadata fixture shared by the
// dynamic-disk tests, avoiding repeated "purpose"/"cache" string literals.
func dynamicDiskMetadataFixture() map[string]interface{} {
	return map[string]interface{}{"purpose": "cache"}
}

// dynamicDisksListResponseFixture is the JSON body returned by the dynamic
// disks list endpoint in TestDynamicDisksClient_List.
const dynamicDisksListResponseFixture = `[
	{
		"name": "my-disk",
		"disk_cid": "disk-cid-1",
		"deployment": "cf",
		"instance": "diego-cell/0",
		"availability_zone": "z1",
		"size": 1024,
		"disk_pool_name": "fast-disks",
		"cpi": "pve",
		"metadata": {"purpose": "cache"}
	},
	{
		"name": "unowned-disk",
		"disk_cid": "disk-cid-2",
		"deployment": null,
		"instance": null,
		"availability_zone": "z2",
		"size": 2048,
		"disk_pool_name": "slow-disks",
		"cpi": "pve"
	}
]`

func TestDynamicDisksClient_List(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/dynamic_disks", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		_, err := fmt.Fprint(w, dynamicDisksListResponseFixture)
		assert.NoError(t, err)
	})
	defer cleanup()

	ctx := context.Background()
	disks, err := client.DynamicDisks().List(ctx)
	require.NoError(t, err)
	require.Len(t, disks, 2)

	first := disks[0]
	assert.Equal(t, testDiskName, first.Name)
	assert.Equal(t, "disk-cid-1", first.DiskCID)
	assert.Equal(t, "cf", first.Deployment)
	assert.Equal(t, "diego-cell/0", first.Instance)
	assert.Equal(t, "z1", first.AvailabilityZone)
	assert.Equal(t, 1024, first.Size)
	assert.Equal(t, testDiskPoolName, first.DiskPoolName)
	assert.Equal(t, "pve", first.CPI)
	assert.Equal(t, dynamicDiskMetadataFixture(), first.Metadata)

	second := disks[1]
	assert.Empty(t, second.Deployment)
	assert.Empty(t, second.Instance)
}

func TestDynamicDisksClient_ListEmpty(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/dynamic_disks", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		_, err := fmt.Fprint(w, `[]`)
		assert.NoError(t, err)
	})
	defer cleanup()

	ctx := context.Background()
	disks, err := client.DynamicDisks().List(ctx)
	require.NoError(t, err)
	assert.Empty(t, disks)
}

func TestDynamicDisksClient_Provide(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/dynamic_disks/provide", req.URL.Path)
		assert.Equal(t, "application/json", req.Header.Get("Content-Type"))

		var body map[string]interface{}
		assert.NoError(t, json.NewDecoder(req.Body).Decode(&body))
		assert.Equal(t, testInstanceUUID, body["instance_id"])
		assert.Equal(t, testDiskName, body["disk_name"])
		assert.Equal(t, testDiskPoolName, body["disk_pool_name"])
		assert.InDelta(t, 1024, body["disk_size"], 0)
		assert.Equal(t, dynamicDiskMetadataFixture(), body["metadata"])

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    201,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.DynamicDisks().Provide(ctx, &boshapi.ProvideDynamicDiskRequest{
		InstanceID:   testInstanceUUID,
		DiskName:     testDiskName,
		DiskPoolName: testDiskPoolName,
		DiskSize:     1024,
		Metadata:     dynamicDiskMetadataFixture(),
	})
	require.NoError(t, err)
	assert.Equal(t, 201, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestDynamicDisksClient_ProvideViaTaskRedirect(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/dynamic_disks/provide", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/tasks/202")
		w.WriteHeader(http.StatusFound)
	})
	mux.HandleFunc("/tasks/202", func(writer http.ResponseWriter, req *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    202,
			State: taskStateQueued,
		})
	})

	client, cleanup := setupTestClient(t, mux.ServeHTTP)
	defer cleanup()

	ctx := context.Background()
	task, err := client.DynamicDisks().Provide(ctx, &boshapi.ProvideDynamicDiskRequest{
		InstanceID:   testInstanceUUID,
		DiskName:     testDiskName,
		DiskPoolName: testDiskPoolName,
		DiskSize:     1024,
	})
	require.NoError(t, err)
	assert.Equal(t, 202, task.ID)
}

func TestDynamicDisksClient_Detach(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/dynamic_disks/my-disk/detach", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    203,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.DynamicDisks().Detach(ctx, testDiskName)
	require.NoError(t, err)
	assert.Equal(t, 203, task.ID)
}

func TestDynamicDisksClient_Detach_EscapesDiskName(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/dynamic_disks/a%2Fb%20c/detach", req.URL.EscapedPath())

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		assert.NoError(t, json.NewEncoder(writer).Encode(boshapi.Task{
			ID:    205,
			State: taskStateQueued,
		}))
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.DynamicDisks().Detach(ctx, "a/b c")
	require.NoError(t, err)
	assert.Equal(t, 205, task.ID)
}

func TestDynamicDisksClient_Delete(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)
		assert.Equal(t, "/dynamic_disks/my-disk", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    204,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.DynamicDisks().Delete(ctx, testDiskName)
	require.NoError(t, err)
	assert.Equal(t, 204, task.ID)
}

func TestDynamicDisksClient_Delete_EscapesDiskName(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/dynamic_disks/a%2Fb%20c", req.URL.EscapedPath())

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		assert.NoError(t, json.NewEncoder(writer).Encode(boshapi.Task{
			ID:    206,
			State: taskStateQueued,
		}))
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.DynamicDisks().Delete(ctx, "a/b c")
	require.NoError(t, err)
	assert.Equal(t, 206, task.ID)
}

func TestDynamicDisksClient_ProvideValidation(t *testing.T) {
	t.Parallel()

	valid := func() *boshapi.ProvideDynamicDiskRequest {
		return &boshapi.ProvideDynamicDiskRequest{
			InstanceID:   testInstanceUUID,
			DiskName:     testDiskName,
			DiskPoolName: testDiskPoolName,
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

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				t.Error("no request should be sent when client-side validation fails")
			})
			defer cleanup()

			ctx := context.Background()
			_, err := client.DynamicDisks().Provide(ctx, testCase.mutate(valid()))
			require.Error(t, err)
			assert.ErrorIs(t, err, testCase.wantErr)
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

func TestDynamicDisksClient_Create(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/dynamic_disks", req.URL.Path)
		assert.Equal(t, "application/json", req.Header.Get("Content-Type"))

		var body map[string]interface{}
		assert.NoError(t, json.NewDecoder(req.Body).Decode(&body))
		assert.Equal(t, "cf", body["deployment_name"])
		assert.Equal(t, "z1", body["az"])
		assert.Equal(t, testDiskName, body["disk_name"])
		assert.Equal(t, testDiskPoolName, body["disk_pool_name"])
		assert.InDelta(t, 1024, body["disk_size"], 0)
		assert.Equal(t, dynamicDiskMetadataFixture(), body["metadata"])

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		assert.NoError(t, json.NewEncoder(writer).Encode(boshapi.Task{
			ID:    205,
			State: taskStateQueued,
		}))
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.DynamicDisks().Create(ctx, &boshapi.CreateDynamicDiskRequest{
		DeploymentName: "cf",
		AZ:             "z1",
		DiskName:       testDiskName,
		DiskPoolName:   testDiskPoolName,
		DiskSize:       1024,
		Metadata:       dynamicDiskMetadataFixture(),
	})
	require.NoError(t, err)
	assert.Equal(t, 205, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestDynamicDisksClient_CreateViaTaskRedirect(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/dynamic_disks", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/tasks/206")
		w.WriteHeader(http.StatusFound)
	})
	mux.HandleFunc("/tasks/206", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		assert.NoError(t, json.NewEncoder(w).Encode(boshapi.Task{
			ID:    206,
			State: taskStateQueued,
		}))
	})

	client, cleanup := setupTestClient(t, mux.ServeHTTP)
	defer cleanup()

	ctx := context.Background()
	task, err := client.DynamicDisks().Create(ctx, &boshapi.CreateDynamicDiskRequest{
		DeploymentName: "cf",
		AZ:             "z1",
		DiskName:       testDiskName,
		DiskPoolName:   testDiskPoolName,
		DiskSize:       1024,
	})
	require.NoError(t, err)
	assert.Equal(t, 206, task.ID)
}

// dynamicDiskCreateValidationCase is one table row for
// TestDynamicDisksClient_CreateValidation.
type dynamicDiskCreateValidationCase struct {
	name    string
	mutate  func(*boshapi.CreateDynamicDiskRequest) *boshapi.CreateDynamicDiskRequest
	wantErr error
}

// dynamicDiskCreateValidationCases builds the Create validation table. It is
// factored out of TestDynamicDisksClient_CreateValidation so the test
// function body only loops over the cases.
func dynamicDiskCreateValidationCases() []dynamicDiskCreateValidationCase {
	return []dynamicDiskCreateValidationCase{
		{
			name: "nil request",
			mutate: func(*boshapi.CreateDynamicDiskRequest) *boshapi.CreateDynamicDiskRequest {
				return nil
			},
			wantErr: boshapi.ErrCreateRequestRequired,
		},
		{
			name: "empty deployment name",
			mutate: func(r *boshapi.CreateDynamicDiskRequest) *boshapi.CreateDynamicDiskRequest {
				r.DeploymentName = ""

				return r
			},
			wantErr: boshapi.ErrDeploymentNameRequired,
		},
		{
			name: "empty AZ",
			mutate: func(r *boshapi.CreateDynamicDiskRequest) *boshapi.CreateDynamicDiskRequest {
				r.AZ = ""

				return r
			},
			wantErr: boshapi.ErrAZRequired,
		},
		{
			name: "empty disk name",
			mutate: func(r *boshapi.CreateDynamicDiskRequest) *boshapi.CreateDynamicDiskRequest {
				r.DiskName = ""

				return r
			},
			wantErr: boshapi.ErrDiskNameRequired,
		},
		{
			name: "empty disk pool name",
			mutate: func(r *boshapi.CreateDynamicDiskRequest) *boshapi.CreateDynamicDiskRequest {
				r.DiskPoolName = ""

				return r
			},
			wantErr: boshapi.ErrDiskPoolNameRequired,
		},
		{
			name: "zero disk size",
			mutate: func(r *boshapi.CreateDynamicDiskRequest) *boshapi.CreateDynamicDiskRequest {
				r.DiskSize = 0

				return r
			},
			wantErr: boshapi.ErrDiskSizeInvalid,
		},
	}
}

func TestDynamicDisksClient_CreateValidation(t *testing.T) {
	t.Parallel()

	valid := func() *boshapi.CreateDynamicDiskRequest {
		return &boshapi.CreateDynamicDiskRequest{
			DeploymentName: "cf",
			AZ:             "z1",
			DiskName:       testDiskName,
			DiskPoolName:   testDiskPoolName,
			DiskSize:       1024,
		}
	}

	for _, testCase := range dynamicDiskCreateValidationCases() {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				t.Error("no request should be sent when client-side validation fails")
			})
			defer cleanup()

			ctx := context.Background()
			_, err := client.DynamicDisks().Create(ctx, testCase.mutate(valid()))
			require.Error(t, err)
			assert.ErrorIs(t, err, testCase.wantErr)
		})
	}
}

func TestDynamicDisksClient_Attach(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/dynamic_disks/my-disk/attach", req.URL.Path)
		assert.Equal(t, "application/json", req.Header.Get("Content-Type"))

		var body map[string]interface{}
		assert.NoError(t, json.NewDecoder(req.Body).Decode(&body))
		assert.Equal(t, testInstanceUUID, body["instance_id"])
		assert.Equal(t, dynamicDiskMetadataFixture(), body["metadata"])

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		assert.NoError(t, json.NewEncoder(writer).Encode(boshapi.Task{
			ID:    207,
			State: taskStateQueued,
		}))
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.DynamicDisks().Attach(ctx, testDiskName, &boshapi.AttachDynamicDiskRequest{
		InstanceID: testInstanceUUID,
		Metadata:   dynamicDiskMetadataFixture(),
	})
	require.NoError(t, err)
	assert.Equal(t, 207, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestDynamicDisksClient_Attach_EscapesDiskName(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/dynamic_disks/a%2Fb%20c/attach", req.URL.EscapedPath())

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		assert.NoError(t, json.NewEncoder(writer).Encode(boshapi.Task{
			ID:    208,
			State: taskStateQueued,
		}))
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.DynamicDisks().Attach(ctx, "a/b c", &boshapi.AttachDynamicDiskRequest{
		InstanceID: testInstanceUUID,
	})
	require.NoError(t, err)
	assert.Equal(t, 208, task.ID)
}

func TestDynamicDisksClient_AttachValidation(t *testing.T) {
	t.Parallel()

	t.Run("empty disk name", func(t *testing.T) {
		t.Parallel()

		client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			t.Error("no request should be sent when client-side validation fails")
		})
		defer cleanup()

		ctx := context.Background()
		_, err := client.DynamicDisks().Attach(ctx, "", &boshapi.AttachDynamicDiskRequest{
			InstanceID: testInstanceUUID,
		})
		require.Error(t, err)
		assert.ErrorIs(t, err, boshapi.ErrDiskNameRequired)
	})

	t.Run("nil request", func(t *testing.T) {
		t.Parallel()

		client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			t.Error("no request should be sent when client-side validation fails")
		})
		defer cleanup()

		ctx := context.Background()
		_, err := client.DynamicDisks().Attach(ctx, testDiskName, nil)
		require.Error(t, err)
		assert.ErrorIs(t, err, boshapi.ErrAttachRequestRequired)
	})

	t.Run("empty instance ID", func(t *testing.T) {
		t.Parallel()

		client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			t.Error("no request should be sent when client-side validation fails")
		})
		defer cleanup()

		ctx := context.Background()
		_, err := client.DynamicDisks().Attach(ctx, testDiskName, &boshapi.AttachDynamicDiskRequest{
			InstanceID: "",
		})
		require.Error(t, err)
		assert.ErrorIs(t, err, boshapi.ErrInstanceIDRequired)
	})
}
