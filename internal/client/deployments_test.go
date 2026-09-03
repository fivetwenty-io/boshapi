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

func TestDeploymentsClient_List(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployments", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, []map[string]interface{}{
			{
				testFieldName: "cf",
				"teams":       []string{"team1"},
				"releases": []map[string]string{
					{testFieldName: "cf", testFieldVersion: testVersion10},
				},
				"stemcells": []map[string]string{
					{testFieldName: "ubuntu", testFieldVersion: testVersion10},
				},
			},
		})
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	deployments, err := client.Deployments().List(ctx, nil)
	require.NoError(t, err)
	require.Len(t, deployments, 1)

	deployment := deployments[0]
	assert.Equal(t, "cf", deployment.Name)
	assert.Equal(t, []string{"team1"}, deployment.Teams)

	require.Len(t, deployment.Releases, 1)
	assert.Equal(t, "cf", deployment.Releases[0].Name)
	assert.Equal(t, testVersion10, deployment.Releases[0].Version)

	require.Len(t, deployment.Stemcells, 1)
	assert.Equal(t, "ubuntu", deployment.Stemcells[0].Name)
	assert.Equal(t, testVersion10, deployment.Stemcells[0].Version)
}

func TestDeploymentsClient_Get(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployments/cf", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, map[string]string{
			"manifest": testManifestCF,
		})
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	deployment, err := client.Deployments().Get(ctx, "cf")
	require.NoError(t, err)
	assert.Equal(t, testManifestCF, deployment.Manifest)
}

func TestDeploymentsClient_Get_EscapesName(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/deployments/a%2Fb%20c", req.URL.EscapedPath())

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, map[string]string{
			"manifest": testManifestCF,
		})
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	deployment, err := client.Deployments().Get(ctx, "a/b c")
	require.NoError(t, err)
	assert.Equal(t, testManifestCF, deployment.Manifest)
}

func TestDeploymentsClient_Deploy(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments", req.URL.Path)
		assert.Equal(t, "text/yaml", req.Header.Get("Content-Type"))

		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)
		assert.NotEmpty(t, body)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, map[string]interface{}{
			"id":                 42,
			taskFieldState:       taskStateQueued,
			taskFieldDescription: taskDescriptionCreate,
		})
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	manifest := testManifestCF
	task, err := client.Deployments().Deploy(ctx, manifest, nil)
	require.NoError(t, err)
	assert.Equal(t, 42, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestDeploymentsClient_DeployWithOptions(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments", req.URL.Path)
		assert.Equal(t, "text/yaml", req.Header.Get("Content-Type"))

		query := req.URL.Query()
		assert.Equal(t, "true", query.Get("recreate"))
		assert.Equal(t, "true", query.Get("recreate_persistent_disks"))
		assert.Equal(t, "true", query.Get("fix"))
		assert.Equal(t, "true", query.Get("dry_run"))
		assert.Equal(t, "*", query.Get("skip_drain"))
		assert.Equal(t, "2", query.Get("canaries"))
		assert.Equal(t, "5", query.Get("max_in_flight"))
		assert.Equal(t, testTimestamp, query.Get("recreate_vms_created_before"))
		assert.Equal(t, "true", query.Get("force_latest_variables"))

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, map[string]interface{}{
			"id":                 45,
			taskFieldState:       taskStateQueued,
			taskFieldDescription: taskDescriptionCreate,
		})
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	task, err := client.Deployments().Deploy(ctx, testManifestCF, &boshapi.DeployOptions{
		Recreate:                 true,
		RecreatePersistent:       true,
		Fix:                      true,
		DryRun:                   true,
		SkipDrain:                "*",
		Canaries:                 "2",
		MaxInFlight:              "5",
		RecreateVMsCreatedBefore: testTimestamp,
		ForceLatestVariables:     true,
	})
	require.NoError(t, err)
	assert.Equal(t, 45, task.ID)
}

func TestDeploymentsClient_DeployRecreateVMsCreatedBeforeRequiresRecreate(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		t.Error("no request should be sent when client-side validation fails")
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	_, err := client.Deployments().Deploy(ctx, testManifestCF, &boshapi.DeployOptions{
		RecreateVMsCreatedBefore: testTimestamp,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, boshapi.ErrRecreateVMsCreatedBeforeRequiresRecreate)
}

func TestDeploymentsClient_DeployInvalidRecreateVMsCreatedBefore(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		t.Error("no request should be sent when client-side validation fails")
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	_, err := client.Deployments().Deploy(ctx, testManifestCF, &boshapi.DeployOptions{
		Recreate:                 true,
		RecreateVMsCreatedBefore: "not-a-timestamp",
	})
	require.Error(t, err)
	assert.ErrorContains(t, err, "RFC 3339")
}

func TestDeploymentsClient_Delete(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)
		assert.Equal(t, "/deployments/cf", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, map[string]interface{}{
			"id":                 43,
			taskFieldState:       taskStateQueued,
			taskFieldDescription: "delete deployment",
		})
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	task, err := client.Deployments().Delete(ctx, "cf", nil)
	require.NoError(t, err)
	assert.Equal(t, 43, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestDeploymentsClient_DeleteWithForce(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)
		assert.Equal(t, "/deployments/cf", req.URL.Path)
		assert.Equal(t, "true", req.URL.Query().Get("force"))

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, map[string]interface{}{
			"id":                 44,
			taskFieldState:       taskStateQueued,
			taskFieldDescription: "delete deployment",
		})
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	task, err := client.Deployments().Delete(ctx, "cf", &boshapi.DeleteDeploymentOptions{Force: true})
	require.NoError(t, err)
	assert.Equal(t, 44, task.ID)
}

func TestDeploymentsClient_Diff(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments/cf/diff", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, map[string]interface{}{
			"diff": [][]string{
				{"name: cf", "name: cf2"},
			},
		})
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	diff, err := client.Deployments().Diff(ctx, "cf", "---\nname: cf2", nil)
	require.NoError(t, err)
	require.NotNil(t, diff)
	require.Len(t, diff.Diff, 1)
	assert.Equal(t, []interface{}{"name: cf", "name: cf2"}, diff.Diff[0])
}
