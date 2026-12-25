package client_test

import (
	"context"
	"io"
	"net/http"
	"sync/atomic"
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

		writeTaskRedirect(writer, 401)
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

		writeTaskRedirect(writer, 501)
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
		_, _ = writer.Write([]byte(`{
			"releases": [{"name": "bpm", "versions": ["1.0.0", "1.1.0"]}],
			"stemcells": [{
				"name": "bosh-warden-boshlite-ubuntu-noble-go_agent",
				"operating_system": "ubuntu-noble",
				"version": "1.100",
				"cid": "sc-cid",
				"cpi": "warden",
				"deployments": [],
				"api_version": null,
				"id": 7
			}],
			"compiled_packages": [{
				"package_name": "golang",
				"stemcell_os": "ubuntu-noble",
				"stemcell_version": "1.100"
			}],
			"orphaned_disks": [{
				"disk_cid": "disk-1",
				"size": 1024,
				"az": "z1",
				"deployment_name": "cf",
				"instance_name": "diego/abc",
				"cloud_properties": {"type": "gp3"},
				"orphaned_at": "2026-10-01 10:00:00 UTC"
			}],
			"orphaned_vms": [{
				"az": "z1",
				"cid": "vm-1",
				"deployment_name": "cf",
				"instance_name": "diego/abc",
				"ip_addresses": ["10.0.0.5"],
				"orphaned_at": "2026-10-01 10:00:00 UTC"
			}],
			"exported_releases": ["blob-1", "blob-2"],
			"dns_blobs": ["dns-1"]
		}`))
	})
	defer cleanup()

	ctx := context.Background()
	result, err := client.Cleanup().DryRun(ctx, nil)
	require.NoError(t, err)

	require.Len(t, result.Releases, 1)
	assert.Equal(t, "bpm", result.Releases[0].Name)
	assert.Equal(t, []string{"1.0.0", "1.1.0"}, result.Releases[0].Versions)

	require.Len(t, result.Stemcells, 1)
	assert.Equal(t, "ubuntu-noble", result.Stemcells[0].OperatingSystem)
	assert.Equal(t, "1.100", result.Stemcells[0].Version)

	require.Len(t, result.CompiledPackages, 1)
	assert.Equal(t, "golang", result.CompiledPackages[0].PackageName)
	assert.Equal(t, "ubuntu-noble", result.CompiledPackages[0].StemcellOS)
	assert.Equal(t, "1.100", result.CompiledPackages[0].StemcellVersion)

	require.Len(t, result.OrphanedDisks, 1)
	assert.Equal(t, "disk-1", result.OrphanedDisks[0].DiskCID)
	assert.Equal(t, "z1", result.OrphanedDisks[0].AZ)

	require.Len(t, result.OrphanedVMs, 1)
	assert.Equal(t, "vm-1", result.OrphanedVMs[0].CID)
	assert.Equal(t, []string{"10.0.0.5"}, result.OrphanedVMs[0].IPAddresses)

	assert.Equal(t, []string{"blob-1", "blob-2"}, result.ExportedReleases)
	assert.Equal(t, []string{"dns-1"}, result.DNSBlobs)
}

func TestCleanupClient_DryRun_SendsOptionsInQuery(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/cleanup/dryrun", req.URL.Path)
		assert.Equal(t, "true", req.URL.Query().Get("remove_all"))
		assert.Equal(t, "true", req.URL.Query().Get("keep_orphaned_disks"))

		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{}`))
	})
	defer cleanup()

	_, err := client.Cleanup().DryRun(context.Background(), &boshapi.CleanupDryRunOptions{
		RemoveAll:         true,
		KeepOrphanedDisks: true,
	})
	require.NoError(t, err)
}

func TestCleanupClient_DryRun_OmitsUnsetOptions(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Empty(t, req.URL.RawQuery)

		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{}`))
	})
	defer cleanup()

	_, err := client.Cleanup().DryRun(context.Background(), &boshapi.CleanupDryRunOptions{})
	require.NoError(t, err)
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

func TestPackagesClient_MatchCompiledPackages(t *testing.T) {
	t.Parallel()

	const manifest = "- name: pkg1\n  fingerprint: fp1\n  sha1: s1\n  stemcell: ubuntu-noble/1.100\n"

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/packages/matches_compiled", req.URL.Path)
		assert.Equal(t, "text/yaml", req.Header.Get("Content-Type"))

		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)
		assert.Equal(t, manifest, string(body))

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []string{"fp1", "fp3"})
	})
	defer cleanup()

	matches, err := client.Packages().MatchCompiledPackages(context.Background(), manifest)
	require.NoError(t, err)
	assert.Equal(t, []string{"fp1", "fp3"}, matches)
}

func TestPackagesClient_MatchCompiledPackages_RejectsAnAnswerThatIsNotAList(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writeString(t, writer, `{"matches":["fp1"]}`)
	})
	defer cleanup()

	_, err := client.Packages().MatchCompiledPackages(context.Background(), "[]")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "parsing compiled package matches")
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
		writeString(t, writer, `{"deployments":[{"name":"cf","version":"abc-123"},{"name":"mysql","version":"def-456"}]}`)
	})
	defer cleanup()

	dv, err := client.DeployedVariables().Get(context.Background(), "admin_password")
	require.NoError(t, err)
	assert.Equal(t, []boshapi.DeployedVariableEntry{
		{Name: "cf", Version: "abc-123"},
		{Name: "mysql", Version: "def-456"},
	}, dv.Deployments)
}

func TestDeployedVariablesClient_GetWithNoDeployments(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writeString(t, writer, `{"deployments":[]}`)
	})
	defer cleanup()

	dv, err := client.DeployedVariables().Get(context.Background(), "unused")
	require.NoError(t, err)
	assert.Empty(t, dv.Deployments)
}

func TestDeploymentConfigsClient_List(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployment_configs", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`[
			{"id": 4, "deployment": "cf", "config": {"id": 12, "type": "cloud", "name": "default"}},
			{"id": 5, "deployment": "diego", "config": {"id": 13, "type": "runtime", "name": "dns"}}
		]`))
	})
	defer cleanup()

	ctx := context.Background()
	configs, err := client.DeploymentConfigs().List(ctx, &boshapi.DeploymentConfigListOptions{
		Deployments: []string{"cf", "diego"},
	})
	require.NoError(t, err)
	require.Len(t, configs, 2)
	assert.Equal(t, 4, configs[0].ID)
	assert.Equal(t, "cf", configs[0].Deployment)
	assert.Equal(t, 12, configs[0].Config.ID)
	assert.Equal(t, testConfigDefault, configs[0].Config.Name)
	assert.Equal(t, testConfigTypeCloud, configs[0].Config.Type)
	assert.Equal(t, "diego", configs[1].Deployment)
	assert.Equal(t, 13, configs[1].Config.ID)
}

func TestDeploymentConfigsClient_List_SendsEachDeploymentAsAnArrayValue(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/deployment_configs", req.URL.Path)
		assert.Equal(t, []string{"cf", "diego"}, req.URL.Query()["deployment[]"])
		assert.Equal(t, "deployment%5B%5D=cf&deployment%5B%5D=diego", req.URL.RawQuery)
		assert.False(t, req.URL.Query().Has("deployment_name"))
		assert.False(t, req.URL.Query().Has("deployment"))

		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`[]`))
	})
	defer cleanup()

	_, err := client.DeploymentConfigs().List(context.Background(), &boshapi.DeploymentConfigListOptions{
		Deployments: []string{"cf", "diego"},
	})
	require.NoError(t, err)
}

func TestDeploymentConfigsClient_List_RefusesToListWithoutADeployment(t *testing.T) {
	t.Parallel()

	var requests atomic.Int32

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		requests.Add(1)

		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`[]`))
	})
	defer cleanup()

	cases := map[string]*boshapi.DeploymentConfigListOptions{
		"nil options":    nil,
		"no deployments": {},
		"empty list":     {Deployments: []string{}},
	}

	for name, opts := range cases {
		configs, err := client.DeploymentConfigs().List(context.Background(), opts)
		require.ErrorIs(t, err, boshapi.ErrDeploymentsRequired, name)
		assert.Nil(t, configs, name)
	}

	assert.Zero(t, requests.Load(), "the director answers an empty list, so nothing is sent")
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

		writeTaskRedirect(writer, 701)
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

		writeTaskRedirect(writer, 702)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.VMs().DeleteVM(ctx, "vm-cid-123")
	require.NoError(t, err)
	assert.Equal(t, 702, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestPackagesClient_DownloadBlob(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/packages/blobs/blob-1", req.URL.Path)
		assert.Empty(t, req.URL.RawQuery)

		writer.Header().Set("Content-Type", "application/octet-stream")
		writer.Header().Set("Content-Disposition", `attachment; filename="package-blob-blob-1"`)
		writeString(t, writer, "package bytes")
	})
	defer cleanup()

	body, err := client.Packages().DownloadBlob(context.Background(), "blob-1")
	require.NoError(t, err)

	defer func() { assert.NoError(t, body.Close()) }()

	data, err := io.ReadAll(body)
	require.NoError(t, err)
	assert.Equal(t, "package bytes", string(data))
}

func TestPackagesClient_DownloadBlob_EscapesID(t *testing.T) {
	t.Parallel()

	var gotURI string

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		gotURI = req.RequestURI

		writeString(t, writer, "ok")
	})
	defer cleanup()

	body, err := client.Packages().DownloadBlob(context.Background(), "a/b c")
	require.NoError(t, err)
	require.NoError(t, body.Close())

	assert.Equal(t, "/packages/blobs/a%2Fb%20c", gotURI)
}

func TestPackagesClient_DownloadBlob_UnknownBlobIsAPIError(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "text/plain")
		writer.WriteHeader(http.StatusBadRequest)
		writeString(t, writer, "Package with blobstore id: blob-9 does not exist")
	})
	defer cleanup()

	body, err := client.Packages().DownloadBlob(context.Background(), "blob-9")
	require.Error(t, err)
	assert.Nil(t, body)

	var apiErr *boshapi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
	assert.Contains(t, apiErr.Description, "blob-9 does not exist")
}

func TestPackagesClient_DownloadBlob_RejectsUnusableIDsBeforeSending(t *testing.T) {
	t.Parallel()

	var hits int

	client, cleanup := setupTestClient(t, func(http.ResponseWriter, *http.Request) {
		hits++
	})
	defer cleanup()

	for _, id := range []string{"", "  "} {
		_, err := client.Packages().DownloadBlob(context.Background(), id)
		require.ErrorIs(t, err, boshapi.ErrBlobstoreIDRequired, "id %q", id)
	}

	for _, id := range []string{".", ".."} {
		_, err := client.Packages().DownloadBlob(context.Background(), id)
		require.ErrorIs(t, err, boshapi.ErrPathSegmentInvalid, "id %q", id)
		assert.Contains(t, err.Error(), "nothing was sent")
	}

	assert.Zero(t, hits, "nothing is sent for an ID that cannot name a blob")
}

// TestResurrectionClient_GetInvertsTheDirectorsFlag pins the director's
// answer, which is {"resurrection": !paused}: a true resurrection means the
// resurrector is running, so Get reports paused as false.
func TestResurrectionClient_GetInvertsTheDirectorsFlag(t *testing.T) {
	t.Parallel()

	tests := []struct {
		body       string
		wantPaused bool
	}{
		{`{"resurrection":true}`, false},
		{`{"resurrection":false}`, true},
	}

	for _, testCase := range tests {
		t.Run(testCase.body, func(t *testing.T) {
			t.Parallel()

			client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
				assert.Equal(t, http.MethodGet, req.Method)
				assert.Equal(t, "/resurrection", req.URL.Path)

				writer.Header().Set("Content-Type", "application/json")
				writeString(t, writer, testCase.body)
			})
			defer cleanup()

			paused, err := client.Resurrection().Get(context.Background())
			require.NoError(t, err)
			assert.Equal(t, testCase.wantPaused, paused)
		})
	}
}

func TestResurrectionClient_GetRejectsAnAnswerWithoutTheFlag(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writeString(t, writer, `{"resurrection_paused":true}`)
	})
	defer cleanup()

	_, err := client.Resurrection().Get(context.Background())
	require.Error(t, err)
}

// TestNetworksClient_ListOrphanedAsksForOrphans mimics the director, which
// answers 500 unless the orphaned query parameter is present and not false.
func TestNetworksClient_ListOrphanedAsksForOrphans(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/networks", req.URL.Path)

		orphaned := req.URL.Query().Get("orphaned")
		if orphaned == "" || orphaned == "false" {
			writer.WriteHeader(http.StatusInternalServerError)
			writeString(t, writer, "listing active networks is not implemented")

			return
		}

		writer.Header().Set("Content-Type", "application/json")
		writeString(t, writer, `[{"name":"net-1","type":"manual","orphaned_at":"2026-01-02 15:04:05 UTC"}]`)
	})
	defer cleanup()

	networks, err := client.Networks().ListOrphaned(context.Background())
	require.NoError(t, err)
	require.Len(t, networks, 1)
	assert.Equal(t, "net-1", networks[0].Name)
}

// A nil request is the zero request. Sending the JSON null would leave the
// director reading remove_all from nothing.
func TestCleanupClient_CleanupSendsTheZeroRequestForNil(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		body, err := io.ReadAll(req.Body)
		if !assert.NoError(t, err) {
			writer.WriteHeader(http.StatusInternalServerError)

			return
		}

		assert.JSONEq(t, `{"config":{"remove_all":false}}`, string(body))

		writeTaskRedirect(writer, 502)
	})
	defer cleanup()

	task, err := client.Cleanup().Cleanup(context.Background(), nil)
	require.NoError(t, err)
	assert.Equal(t, 502, task.ID)
}
