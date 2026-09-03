package client_test

import (
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReleasesClient_List(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/releases", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, []boshapi.Release{
			{
				Name: "cf",
				ReleaseVersions: []boshapi.ReleaseVersion{
					{
						Version:           testVersion10,
						CommitHash:        testAgentIDABC,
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
	assert.Equal(t, testVersion10, releases[0].ReleaseVersions[0].Version)
	assert.Equal(t, testAgentIDABC, releases[0].ReleaseVersions[0].CommitHash)
	assert.True(t, releases[0].ReleaseVersions[0].CurrentlyDeployed)
}

func TestReleasesClient_Get(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/releases/cf", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.ReleaseDetail{
			Name: "cf",
			Versions: []boshapi.ReleaseVersion{
				{
					Version: testVersion10,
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
	assert.Equal(t, testVersion10, release.Versions[0].Version)
}

func TestReleasesClient_GetWithVersion(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/releases/cf", req.URL.Path)
		assert.Equal(t, testVersion10, req.URL.Query().Get(testFieldVersion))

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.ReleaseDetail{
			Name: "cf",
			Versions: []boshapi.ReleaseVersion{
				{
					Version: testVersion10,
				},
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	release, err := client.Releases().Get(ctx, "cf", &boshapi.ReleaseGetOptions{Version: testVersion10})
	require.NoError(t, err)
	assert.Equal(t, "cf", release.Name)
	require.Len(t, release.Versions, 1)
	assert.Equal(t, testVersion10, release.Versions[0].Version)
}

func TestReleasesClient_Upload(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/releases", req.URL.Path)

		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)
		assert.Contains(t, string(body), `"location":"https://example.com/release.tgz"`)
		assert.Contains(t, string(body), `"sha1":"abc123"`)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    200,
			State: taskStateQueued,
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
	assert.Equal(t, taskStateQueued, task.State)
}

func TestReleasesClient_Delete(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)
		assert.Equal(t, "/releases/cf", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    201,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Releases().Delete(ctx, "cf", nil)
	require.NoError(t, err)
	assert.Equal(t, 201, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestReleasesClient_DeleteWithOptions(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)
		assert.Equal(t, "/releases/cf", req.URL.Path)
		assert.Equal(t, testVersion10, req.URL.Query().Get(testFieldVersion))
		assert.Equal(t, "true", req.URL.Query().Get("force"))

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    202,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Releases().Delete(ctx, "cf", &boshapi.DeleteReleaseOptions{Version: testVersion10, Force: true})
	require.NoError(t, err)
	assert.Equal(t, 202, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestReleasesClient_ExportRelease(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/releases/export", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, boshapi.Task{
			ID:    203,
			State: taskStateQueued,
		})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Releases().ExportRelease(ctx, &boshapi.ExportReleaseRequest{})
	require.NoError(t, err)
	assert.Equal(t, 203, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}
