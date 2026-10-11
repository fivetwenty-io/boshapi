package client_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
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
		_, _ = writer.Write([]byte(`[
			{
				"name": "bosh-warden-boshlite-ubuntu-jammy-go_agent",
				"operating_system": "ubuntu-jammy",
				"version": "1.100",
				"cid": "sc-123",
				"cpi": "warden",
				"deployments": [{"name": "cf"}],
				"api_version": 3,
				"id": 9
			},
			{
				"name": "bosh-warden-boshlite-ubuntu-jammy-go_agent",
				"operating_system": "ubuntu-jammy",
				"version": "1.99",
				"cid": "sc-122",
				"cpi": "",
				"deployments": [],
				"api_version": null,
				"id": 8
			}
		]`))
	})
	defer cleanup()

	ctx := context.Background()
	stemcells, err := client.Stemcells().List(ctx)
	require.NoError(t, err)
	require.Len(t, stemcells, 2)

	assert.Equal(t, "bosh-warden-boshlite-ubuntu-jammy-go_agent", stemcells[0].Name)
	assert.Equal(t, "ubuntu-jammy", stemcells[0].OperatingSystem)
	assert.Equal(t, "1.100", stemcells[0].Version)
	assert.Equal(t, "sc-123", stemcells[0].CID)
	assert.Equal(t, 9, stemcells[0].ID)
	assert.Equal(t, 3, stemcells[0].APIVersion)
	assert.True(t, stemcells[0].IsInUse())

	assert.Equal(t, 8, stemcells[1].ID)
	assert.False(t, stemcells[1].IsInUse())
}

func TestStemcellsClient_Upload(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/stemcells", req.URL.Path)

		writeTaskRedirect(writer, 50)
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

// TestStemcellsClient_UploadReadsFixFromTheQuery mimics the director, which
// reads fix only from the query and location and sha1 only from the body.
func TestStemcellsClient_UploadReadsFixFromTheQuery(t *testing.T) {
	t.Parallel()

	var gotBody map[string]any

	var gotQuery url.Values

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/stemcells", req.URL.Path)

		gotQuery = req.URL.Query()
		assert.NoError(t, json.NewDecoder(req.Body).Decode(&gotBody))

		writeTaskRedirect(writer, 52)
	})
	defer cleanup()

	_, err := client.Stemcells().Upload(context.Background(), &boshapi.UploadStemcellOptions{
		URL:  "https://example.com/stemcell.tgz",
		SHA1: "abc123",
		Fix:  true,
	})
	require.NoError(t, err)
	assert.Equal(t, "true", gotQuery.Get("fix"))
	assert.Equal(t, map[string]any{"location": "https://example.com/stemcell.tgz", "sha1": "abc123"}, gotBody)
}

func TestStemcellsClient_UploadSendsNoFixByDefault(t *testing.T) {
	t.Parallel()

	var gotQuery url.Values

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		gotQuery = req.URL.Query()

		writeTaskRedirect(writer, 53)
	})
	defer cleanup()

	_, err := client.Stemcells().Upload(context.Background(), &boshapi.UploadStemcellOptions{URL: "https://example.com/s.tgz"})
	require.NoError(t, err)
	assert.NotContains(t, gotQuery, "fix")
}

func TestStemcellsClient_Delete(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)
		assert.Equal(t, "/stemcells/ubuntu/1.100", req.URL.Path)

		writeTaskRedirect(writer, 51)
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

	var gotBody map[string]any

	// The director requires the name and version inside a stemcell object
	// and answers 400 for any other shape.
	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/stemcell_uploads", req.URL.Path)
		assert.NoError(t, json.NewDecoder(req.Body).Decode(&gotBody))

		stemcell, ok := gotBody["stemcell"].(map[string]any)
		if !ok || stemcell["name"] == nil || stemcell["version"] == nil {
			writer.WriteHeader(http.StatusBadRequest)

			return
		}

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
	assert.Equal(t, map[string]any{
		"stemcell": map[string]any{
			"name":    "bosh-warden-boshlite-ubuntu-jammy-go_agent",
			"version": "1.100",
		},
	}, gotBody)
}
