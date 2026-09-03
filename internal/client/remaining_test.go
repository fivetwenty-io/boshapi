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

func TestLocksClient_List(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/locks", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.Lock{
			{
				Type:     testObjectTypeDeployment,
				Resource: []string{"cf"},
				Timeout:  "1800",
				TaskID:   "1",
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	locks, err := client.Locks().List(ctx)
	require.NoError(t, err)
	require.Len(t, locks, 1)
	assert.Equal(t, testObjectTypeDeployment, locks[0].Type)
	assert.Equal(t, []string{"cf"}, locks[0].Resource)
	assert.Equal(t, "1800", locks[0].Timeout)
	assert.Equal(t, "1", locks[0].TaskID)
}

func TestNetworksClient_ListOrphaned(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/networks", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.OrphanedNetwork{
			{
				Name:       "net-1",
				Type:       "manual",
				OrphanedAt: testDate,
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	networks, err := client.Networks().ListOrphaned(ctx)
	require.NoError(t, err)
	require.Len(t, networks, 1)
	assert.Equal(t, "net-1", networks[0].Name)
	assert.Equal(t, "manual", networks[0].Type)
	assert.Equal(t, testDate, networks[0].OrphanedAt)
}

func TestNetworksClient_DeleteOrphaned(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)
		assert.Equal(t, "/networks/net-1", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.Task{ID: 401, State: taskStateQueued})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Networks().DeleteOrphaned(ctx, "net-1")
	require.NoError(t, err)
	assert.Equal(t, 401, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestOrphanedVMsClient_List(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/orphaned_vms", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.OrphanedVM{
			{
				CID:            "vm-123",
				OrphanedAt:     testDate,
				DeploymentName: "cf",
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	vms, err := client.OrphanedVMs().List(ctx)
	require.NoError(t, err)
	require.Len(t, vms, 1)
	assert.Equal(t, "vm-123", vms[0].CID)
	assert.Equal(t, testDate, vms[0].OrphanedAt)
	assert.Equal(t, "cf", vms[0].DeploymentName)
}

func TestResurrectionClient_Get(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/resurrection", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.ResurrectionState{
			Paused: false,
		})
	})
	defer cleanup()

	ctx := context.Background()
	paused, err := client.Resurrection().Get(ctx)
	require.NoError(t, err)
	assert.False(t, paused)
}

func TestResurrectionClient_Set(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)
		assert.Equal(t, "/resurrection", req.URL.Path)

		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)
		assert.Contains(t, string(body), `"resurrection_paused":true`)

		writer.WriteHeader(http.StatusOK)
	})
	defer cleanup()

	ctx := context.Background()
	err := client.Resurrection().Set(ctx, true)
	require.NoError(t, err)
}

func TestCleanupClient_Cleanup(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/cleanup", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.Task{ID: 501, State: taskStateQueued})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Cleanup().Cleanup(ctx, &boshapi.CleanupRequest{})
	require.NoError(t, err)
	assert.Equal(t, 501, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestCleanupClient_DryRun(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/cleanup/dryrun", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.CleanupDryRunResult{
			OrphanedDisks: 2,
			Releases:      3,
		})
	})
	defer cleanup()

	ctx := context.Background()
	result, err := client.Cleanup().DryRun(ctx, nil)
	require.NoError(t, err)
	assert.Equal(t, 2, result.OrphanedDisks)
	assert.Equal(t, 3, result.Releases)
}

func TestPackagesClient_MatchPackages(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/packages/matches", req.URL.Path)
		assert.Equal(t, "text/yaml", req.Header.Get("Content-Type"))

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []string{"pkg1", "pkg2"})
	})
	defer cleanup()

	ctx := context.Background()
	matches, err := client.Packages().MatchPackages(ctx, "name: test\nversion: 1")
	require.NoError(t, err)
	require.Len(t, matches, 2)
	assert.Equal(t, "pkg1", matches[0])
	assert.Equal(t, "pkg2", matches[1])
}

func TestSSHClient_Setup(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments/cf/ssh", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.Task{ID: 601, State: taskStateQueued})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.SSHClient().Setup(ctx, "cf", &boshapi.SSHRequest{})
	require.NoError(t, err)
	assert.Equal(t, 601, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestVariablesClient_List(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployments/cf/variables", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.Variable{
			{
				ID:   "1",
				Name: "admin_password",
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	vars, err := client.Variables().List(ctx, "cf")
	require.NoError(t, err)
	require.Len(t, vars, 1)
	assert.Equal(t, "1", vars[0].ID)
	assert.Equal(t, "admin_password", vars[0].Name)
}

func TestDeployedVariablesClient_Get(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployed_variables/admin_password", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.DeployedVariableUsage{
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
	dv, err := client.DeployedVariables().Get(ctx, "admin_password")
	require.NoError(t, err)
	assert.Equal(t, "admin_password", dv.VariableName)
	require.Len(t, dv.Deployments, 1)
	assert.Equal(t, "cf", dv.Deployments[0].DeploymentName)
	assert.Equal(t, "1", dv.Deployments[0].VariableID)
}

func TestDeploymentConfigsClient_List(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployment_configs", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.DeploymentConfig{
			{
				ID:   "1",
				Name: testConfigDefault,
				Type: testConfigTypeCloud,
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	configs, err := client.DeploymentConfigs().List(ctx, nil)
	require.NoError(t, err)
	require.Len(t, configs, 1)
	assert.Equal(t, "1", configs[0].ID)
	assert.Equal(t, testConfigDefault, configs[0].Name)
	assert.Equal(t, testConfigTypeCloud, configs[0].Type)
}

func TestVMsClient_List(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployments/cf/vms", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.VM{
			{
				AgentID: testAgentIDABC,
				CID:     "vm-1",
				Job:     testJobWeb,
				Index:   0,
				ID:      "uuid-1",
				IPs:     []string{testIPAddress},
				Active:  true,
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	vms, err := client.VMs().List(ctx, "cf")
	require.NoError(t, err)
	require.Len(t, vms, 1)
	assert.Equal(t, testAgentIDABC, vms[0].AgentID)
	assert.Equal(t, "vm-1", vms[0].CID)
	assert.Equal(t, testJobWeb, vms[0].Job)
	assert.Equal(t, 0, vms[0].Index)
	assert.Equal(t, "uuid-1", vms[0].ID)
	assert.Equal(t, []string{testIPAddress}, vms[0].IPs)
	assert.True(t, vms[0].Active)
}

func TestVMsClient_ListDetailed(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployments/cf/vms", req.URL.Path)
		assert.Equal(t, "full", req.URL.Query().Get("format"))

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.Task{ID: 701, State: taskStateQueued})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.VMs().ListDetailed(ctx, "cf")
	require.NoError(t, err)
	assert.Equal(t, 701, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestVMsClient_DeleteVM(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)
		assert.Equal(t, "/vms/vm-cid-123", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.Task{ID: 702, State: taskStateQueued})
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.VMs().DeleteVM(ctx, "vm-cid-123")
	require.NoError(t, err)
	assert.Equal(t, 702, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}
