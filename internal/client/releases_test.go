package client_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/fivetwenty-io/boshapi/v1/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReleasesClient_List(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/releases", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode([]boshapi.Release{
			{
				Name: "cf",
				ReleaseVersions: []boshapi.ReleaseVersion{
					{
						Version:           "1.0",
						CommitHash:        "abc",
						CurrentlyDeployed: true,
					},
				},
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	releases, err := client.Releases().List(ctx)
	require.NoError(t, err)
	require.Len(t, releases, 1)
	assert.Equal(t, "cf", releases[0].Name)
	require.Len(t, releases[0].ReleaseVersions, 1)
	assert.Equal(t, "1.0", releases[0].ReleaseVersions[0].Version)
	assert.Equal(t, "abc", releases[0].ReleaseVersions[0].CommitHash)
	assert.True(t, releases[0].ReleaseVersions[0].CurrentlyDeployed)
}

func TestReleasesClient_Get(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/releases/cf", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.ReleaseDetail{
			Name: "cf",
			Versions: []boshapi.ReleaseVersion{
				{
					Version: "1.0",
				},
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	release, err := client.Releases().Get(ctx, "cf", nil)
	require.NoError(t, err)
	assert.Equal(t, "cf", release.Name)
	require.Len(t, release.Versions, 1)
	assert.Equal(t, "1.0", release.Versions[0].Version)
}

func TestReleasesClient_GetWithVersion(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/releases/cf", r.URL.Path)
		assert.Equal(t, "1.0", r.URL.Query().Get("version"))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.ReleaseDetail{
			Name: "cf",
			Versions: []boshapi.ReleaseVersion{
				{
					Version: "1.0",
				},
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	release, err := client.Releases().Get(ctx, "cf", &boshapi.ReleaseGetOptions{Version: "1.0"})
	require.NoError(t, err)
	assert.Equal(t, "cf", release.Name)
	require.Len(t, release.Versions, 1)
	assert.Equal(t, "1.0", release.Versions[0].Version)
}

func TestReleasesClient_Upload(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/releases", r.URL.Path)

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		assert.Contains(t, string(body), `"location":"https://example.com/release.tgz"`)
		assert.Contains(t, string(body), `"sha1":"abc123"`)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    200,
			State: "queued",
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Releases().Upload(ctx, &boshapi.UploadReleaseOptions{
		URL:  "https://example.com/release.tgz",
		SHA1: "abc123",
	})
	require.NoError(t, err)
	assert.Equal(t, 200, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestReleasesClient_Delete(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/releases/cf", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    201,
			State: "queued",
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Releases().Delete(ctx, "cf", nil)
	require.NoError(t, err)
	assert.Equal(t, 201, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestReleasesClient_DeleteWithOptions(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/releases/cf", r.URL.Path)
		assert.Equal(t, "1.0", r.URL.Query().Get("version"))
		assert.Equal(t, "true", r.URL.Query().Get("force"))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    202,
			State: "queued",
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Releases().Delete(ctx, "cf", &boshapi.DeleteReleaseOptions{Version: "1.0", Force: true})
	require.NoError(t, err)
	assert.Equal(t, 202, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestReleasesClient_ExportRelease(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/releases/export", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(boshapi.Task{
			ID:    203,
			State: "queued",
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Releases().ExportRelease(ctx, &boshapi.ExportReleaseRequest{})
	require.NoError(t, err)
	assert.Equal(t, 203, task.ID)
	assert.Equal(t, "queued", task.State)
}
