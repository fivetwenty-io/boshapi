package client_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeploymentsClient_List(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/deployments", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode([]map[string]interface{}{
			{
				"name":  "cf",
				"teams": []string{"team1"},
				"releases": []map[string]string{
					{"name": "cf", "version": "1.0"},
				},
				"stemcells": []map[string]string{
					{"name": "ubuntu", "version": "1.0"},
				},
			},
		})
	})

	c, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	deployments, err := c.Deployments().List(ctx, nil)
	require.NoError(t, err)
	require.Len(t, deployments, 1)

	d := deployments[0]
	assert.Equal(t, "cf", d.Name)
	assert.Equal(t, []string{"team1"}, d.Teams)

	require.Len(t, d.Releases, 1)
	assert.Equal(t, "cf", d.Releases[0].Name)
	assert.Equal(t, "1.0", d.Releases[0].Version)

	require.Len(t, d.Stemcells, 1)
	assert.Equal(t, "ubuntu", d.Stemcells[0].Name)
	assert.Equal(t, "1.0", d.Stemcells[0].Version)
}

func TestDeploymentsClient_Get(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/deployments/cf", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{
			"manifest": "---\nname: cf",
		})
	})

	c, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	deployment, err := c.Deployments().Get(ctx, "cf")
	require.NoError(t, err)
	assert.Equal(t, "---\nname: cf", deployment.Manifest)
}

func TestDeploymentsClient_Get_EscapesName(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/deployments/a%2Fb%20c", req.URL.EscapedPath())

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		assert.NoError(t, json.NewEncoder(writer).Encode(map[string]string{
			"manifest": "---\nname: cf",
		}))
	})

	c, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	deployment, err := c.Deployments().Get(ctx, "a/b c")
	require.NoError(t, err)
	assert.Equal(t, "---\nname: cf", deployment.Manifest)
}

func TestDeploymentsClient_Deploy(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/deployments", r.URL.Path)
		assert.Equal(t, "text/yaml", r.Header.Get("Content-Type"))

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		assert.NotEmpty(t, body)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"id":          42,
			"state":       "queued",
			"description": "create deployment",
		})
	})

	c, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	manifest := "---\nname: cf"
	task, err := c.Deployments().Deploy(ctx, manifest, nil)
	require.NoError(t, err)
	assert.Equal(t, 42, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestDeploymentsClient_DeployWithOptions(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/deployments", r.URL.Path)
		assert.Equal(t, "text/yaml", r.Header.Get("Content-Type"))

		q := r.URL.Query()
		assert.Equal(t, "true", q.Get("recreate"))
		assert.Equal(t, "true", q.Get("recreate_persistent_disks"))
		assert.Equal(t, "true", q.Get("fix"))
		assert.Equal(t, "true", q.Get("dry_run"))
		assert.Equal(t, "*", q.Get("skip_drain"))
		assert.Equal(t, "2", q.Get("canaries"))
		assert.Equal(t, "5", q.Get("max_in_flight"))
		assert.Equal(t, "2026-01-02T15:04:05Z", q.Get("recreate_vms_created_before"))
		assert.Equal(t, "true", q.Get("force_latest_variables"))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"id":          45,
			"state":       "queued",
			"description": "create deployment",
		})
	})

	c, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	task, err := c.Deployments().Deploy(ctx, "---\nname: cf", &boshapi.DeployOptions{
		Recreate:                 true,
		RecreatePersistent:       true,
		Fix:                      true,
		DryRun:                   true,
		SkipDrain:                "*",
		Canaries:                 "2",
		MaxInFlight:              "5",
		RecreateVMsCreatedBefore: "2026-01-02T15:04:05Z",
		ForceLatestVariables:     true,
	})
	require.NoError(t, err)
	assert.Equal(t, 45, task.ID)
}

func TestDeploymentsClient_DeployRecreateVMsCreatedBeforeRequiresRecreate(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("no request should be sent when client-side validation fails")
	})

	c, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	_, err := c.Deployments().Deploy(ctx, "---\nname: cf", &boshapi.DeployOptions{
		RecreateVMsCreatedBefore: "2026-01-02T15:04:05Z",
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, boshapi.ErrRecreateVMsCreatedBeforeRequiresRecreate)
}

func TestDeploymentsClient_DeployInvalidRecreateVMsCreatedBefore(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("no request should be sent when client-side validation fails")
	})

	c, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	_, err := c.Deployments().Deploy(ctx, "---\nname: cf", &boshapi.DeployOptions{
		Recreate:                 true,
		RecreateVMsCreatedBefore: "not-a-timestamp",
	})
	require.Error(t, err)
	assert.ErrorContains(t, err, "RFC 3339")
}

func TestDeploymentsClient_Delete(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/deployments/cf", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"id":          43,
			"state":       "queued",
			"description": "delete deployment",
		})
	})

	c, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	task, err := c.Deployments().Delete(ctx, "cf", nil)
	require.NoError(t, err)
	assert.Equal(t, 43, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestDeploymentsClient_DeleteWithForce(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/deployments/cf", r.URL.Path)
		assert.Equal(t, "true", r.URL.Query().Get("force"))

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"id":          44,
			"state":       "queued",
			"description": "delete deployment",
		})
	})

	c, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	task, err := c.Deployments().Delete(ctx, "cf", &boshapi.DeleteDeploymentOptions{Force: true})
	require.NoError(t, err)
	assert.Equal(t, 44, task.ID)
}

func TestDeploymentsClient_Diff(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/deployments/cf/diff", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"diff": [][]string{
				{"name: cf", "name: cf2"},
			},
		})
	})

	c, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	diff, err := c.Deployments().Diff(ctx, "cf", "---\nname: cf2", nil)
	require.NoError(t, err)
	require.NotNil(t, diff)
	require.Len(t, diff.Diff, 1)
	assert.Equal(t, []interface{}{"name: cf", "name: cf2"}, diff.Diff[0])
}
