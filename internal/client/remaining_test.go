package client_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/fivetwenty-io/boshapi/v1/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLocksClient_List(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/locks", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]boshapi.Lock{
			{
				Type:     "deployment",
				Resource: []string{"cf"},
				Timeout:  "1800",
				TaskID:   "1",
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	locks, err := c.Locks().List(ctx)
	require.NoError(t, err)
	require.Len(t, locks, 1)
	assert.Equal(t, "deployment", locks[0].Type)
	assert.Equal(t, []string{"cf"}, locks[0].Resource)
	assert.Equal(t, "1800", locks[0].Timeout)
	assert.Equal(t, "1", locks[0].TaskID)
}

func TestNetworksClient_ListOrphaned(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/networks", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]boshapi.OrphanedNetwork{
			{
				Name:       "net-1",
				Type:       "manual",
				OrphanedAt: "2024-01-01",
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	networks, err := c.Networks().ListOrphaned(ctx)
	require.NoError(t, err)
	require.Len(t, networks, 1)
	assert.Equal(t, "net-1", networks[0].Name)
	assert.Equal(t, "manual", networks[0].Type)
	assert.Equal(t, "2024-01-01", networks[0].OrphanedAt)
}

func TestNetworksClient_DeleteOrphaned(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/networks/net-1", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.Task{ID: 401, State: "queued"})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := c.Networks().DeleteOrphaned(ctx, "net-1")
	require.NoError(t, err)
	assert.Equal(t, 401, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestOrphanedVMsClient_List(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/orphaned_vms", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]boshapi.OrphanedVM{
			{
				CID:            "vm-123",
				OrphanedAt:     "2024-01-01",
				DeploymentName: "cf",
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	vms, err := c.OrphanedVMs().List(ctx)
	require.NoError(t, err)
	require.Len(t, vms, 1)
	assert.Equal(t, "vm-123", vms[0].CID)
	assert.Equal(t, "2024-01-01", vms[0].OrphanedAt)
	assert.Equal(t, "cf", vms[0].DeploymentName)
}

func TestResurrectionClient_Get(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/resurrection", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.ResurrectionState{
			Paused: false,
		})
	})
	defer cleanup()

	ctx := context.Background()
	paused, err := c.Resurrection().Get(ctx)
	require.NoError(t, err)
	assert.False(t, paused)
}

func TestResurrectionClient_Set(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPut, r.Method)
		assert.Equal(t, "/resurrection", r.URL.Path)

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		assert.True(t, strings.Contains(string(body), `"resurrection_paused":true`))

		w.WriteHeader(http.StatusOK)
	})
	defer cleanup()

	ctx := context.Background()
	err := c.Resurrection().Set(ctx, true)
	require.NoError(t, err)
}

func TestCleanupClient_Cleanup(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/cleanup", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.Task{ID: 501, State: "queued"})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := c.Cleanup().Cleanup(ctx, &boshapi.CleanupRequest{})
	require.NoError(t, err)
	assert.Equal(t, 501, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestCleanupClient_DryRun(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/cleanup/dryrun", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.CleanupDryRunResult{
			OrphanedDisks: 2,
			Releases:      3,
		})
	})
	defer cleanup()

	ctx := context.Background()
	result, err := c.Cleanup().DryRun(ctx, nil)
	require.NoError(t, err)
	assert.Equal(t, 2, result.OrphanedDisks)
	assert.Equal(t, 3, result.Releases)
}

func TestPackagesClient_MatchPackages(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/packages/matches", r.URL.Path)
		assert.Equal(t, "text/yaml", r.Header.Get("Content-Type"))

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]string{"pkg1", "pkg2"})
	})
	defer cleanup()

	ctx := context.Background()
	matches, err := c.Packages().MatchPackages(ctx, "name: test\nversion: 1")
	require.NoError(t, err)
	require.Len(t, matches, 2)
	assert.Equal(t, "pkg1", matches[0])
	assert.Equal(t, "pkg2", matches[1])
}

func TestSSHClient_Setup(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/deployments/cf/ssh", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.Task{ID: 601, State: "queued"})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := c.SSHClient().Setup(ctx, "cf", &boshapi.SSHRequest{})
	require.NoError(t, err)
	assert.Equal(t, 601, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestVariablesClient_List(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/deployments/cf/variables", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]boshapi.Variable{
			{
				ID:   "1",
				Name: "admin_password",
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	vars, err := c.Variables().List(ctx, "cf")
	require.NoError(t, err)
	require.Len(t, vars, 1)
	assert.Equal(t, "1", vars[0].ID)
	assert.Equal(t, "admin_password", vars[0].Name)
}

func TestDeployedVariablesClient_Get(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/deployed_variables/admin_password", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.DeployedVariableUsage{
			VariableName: "admin_password",
			Deployments: []boshapi.DeployedVariableEntry{
				{
					DeploymentName: "cf",
					VariableID:     "1",
				},
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	dv, err := c.DeployedVariables().Get(ctx, "admin_password")
	require.NoError(t, err)
	assert.Equal(t, "admin_password", dv.VariableName)
	require.Len(t, dv.Deployments, 1)
	assert.Equal(t, "cf", dv.Deployments[0].DeploymentName)
	assert.Equal(t, "1", dv.Deployments[0].VariableID)
}

func TestDeploymentConfigsClient_List(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/deployment_configs", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]boshapi.DeploymentConfig{
			{
				ID:   "1",
				Name: "default",
				Type: "cloud",
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	configs, err := c.DeploymentConfigs().List(ctx, nil)
	require.NoError(t, err)
	require.Len(t, configs, 1)
	assert.Equal(t, "1", configs[0].ID)
	assert.Equal(t, "default", configs[0].Name)
	assert.Equal(t, "cloud", configs[0].Type)
}

func TestVMsClient_List(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/deployments/cf/vms", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]boshapi.VM{
			{
				AgentID: "abc",
				CID:     "vm-1",
				Job:     "web",
				Index:   0,
				ID:      "uuid-1",
				IPs:     []string{"10.0.0.1"},
				Active:  true,
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	vms, err := c.VMs().List(ctx, "cf")
	require.NoError(t, err)
	require.Len(t, vms, 1)
	assert.Equal(t, "abc", vms[0].AgentID)
	assert.Equal(t, "vm-1", vms[0].CID)
	assert.Equal(t, "web", vms[0].Job)
	assert.Equal(t, 0, vms[0].Index)
	assert.Equal(t, "uuid-1", vms[0].ID)
	assert.Equal(t, []string{"10.0.0.1"}, vms[0].IPs)
	assert.True(t, vms[0].Active)
}

func TestVMsClient_ListDetailed(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/deployments/cf/vms", r.URL.Path)
		assert.Equal(t, "full", r.URL.Query().Get("format"))

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.Task{ID: 701, State: "queued"})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := c.VMs().ListDetailed(ctx, "cf")
	require.NoError(t, err)
	assert.Equal(t, 701, task.ID)
	assert.Equal(t, "queued", task.State)
}

func TestVMsClient_DeleteVM(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/vms/vm-cid-123", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.Task{ID: 702, State: "queued"})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := c.VMs().DeleteVM(ctx, "vm-cid-123")
	require.NoError(t, err)
	assert.Equal(t, 702, task.ID)
	assert.Equal(t, "queued", task.State)
}
