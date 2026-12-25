package boshapi_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func cloudProperty(t *testing.T, details boshapi.VMDetails, name string) any {
	t.Helper()

	properties, ok := details.CloudProperties.(map[string]any)
	require.True(t, ok, "cloud properties are a %T", details.CloudProperties)

	return properties[name]
}

func readFixture(t *testing.T, name string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)

	return string(data)
}

func TestParseVMDetailsReadsEveryKeyTheDirectorWrites(t *testing.T) {
	t.Parallel()

	vms, err := boshapi.ParseVMDetails(readFixture(t, "vm_details_full.jsonl"))
	require.NoError(t, err)
	require.Len(t, vms, 2)

	first := vms[0]
	assert.Equal(t, "7f3d5c0e-2a9b-4a53-8f6e-0c1d2e3f4a5b", first.AgentID)
	assert.Equal(t, "redis", first.JobName)
	require.NotNil(t, first.Index)
	assert.Equal(t, 0, *first.Index)
	assert.Equal(t, "b2c3d4e5-f6a7-4b8c-9d0e-1f2a3b4c5d6e", first.ID)
	assert.Equal(t, "redis-svc", first.DeploymentName)
	assert.Equal(t, "small", first.ResourcePool)
	assert.Equal(t, "running", first.JobState)
	assert.Equal(t, "running", first.ProcessState)
	assert.Equal(t, "started", first.State)
	assert.True(t, first.Bootstrap)
	assert.Equal(t, []string{"10.0.16.11"}, first.IPs)
	assert.Equal(t, []string{"0.redis.default.redis-svc.bosh"}, first.DNS)
	assert.Equal(t, "z1", first.AZ)
	assert.Equal(t, "small", first.VMType)
	assert.Equal(t, "i-0a1b2c3d4e5f60718", first.VMCID)
	assert.Equal(t, "vol-0f1e2d3c4b5a69788", first.DiskCID)
	assert.Equal(t, []string{"vol-0f1e2d3c4b5a69788"}, first.DiskCIDs)
	assert.False(t, first.Ignore)
	assert.Equal(t, "2026-09-30T14:03:22Z", first.VMCreatedAt)
	require.NotNil(t, first.Active)
	assert.True(t, *first.Active)
	assert.Equal(t, boshapi.VMStemcell{Name: "bosh-aws-xen-hvm-ubuntu-noble-go_agent", Version: "1.90", APIVersion: 3}, first.Stemcell)
	assert.Equal(t, "m5.large", cloudProperty(t, first, "instance_type"))

	require.Len(t, first.Processes, 2)
	assert.Equal(t, "redis", first.Processes[0].Name)
	assert.Equal(t, "running", first.Processes[0].State)
	require.NotNil(t, first.Processes[0].Uptime)
	assert.Equal(t, int64(172700), first.Processes[0].Uptime.Secs)
	require.NotNil(t, first.Processes[0].Mem)
	assert.Equal(t, int64(20480), first.Processes[0].Mem.KB)
	assert.InDelta(t, 0.3, first.Processes[0].Mem.Percent, 0.0001)
	require.NotNil(t, first.Processes[0].CPU)
	assert.InDelta(t, 0.7, first.Processes[0].CPU.Total, 0.0001)
	assert.Equal(t, "failing", first.Processes[1].State)

	require.NotNil(t, first.Vitals)
	assert.Equal(t, "3.4", first.Vitals.CPU.User)
	assert.Equal(t, "1048576", first.Vitals.Mem.KB)
	assert.Equal(t, "13", first.Vitals.Mem.Percent)
	assert.Equal(t, "0", first.Vitals.Swap.KB)
	assert.Equal(t, []string{"0.10", "0.08", "0.05"}, first.Vitals.Load)
	assert.Equal(t, "44", first.Vitals.Disk["system"].Percent)
	assert.Equal(t, "7", first.Vitals.Disk["ephemeral"].Percent)
	assert.Equal(t, "0", first.Vitals.Disk["persistent"].InodePercent)
	require.NotNil(t, first.Vitals.Uptime)
	assert.Equal(t, int64(172800), first.Vitals.Uptime.Secs)
}

func TestParseVMDetailsCopiesDiskCIDWhenDiskCIDsIsEmpty(t *testing.T) {
	t.Parallel()

	vms, err := boshapi.ParseVMDetails(readFixture(t, "vm_details_full.jsonl"))
	require.NoError(t, err)
	require.Len(t, vms, 2)

	assert.Equal(t, "vol-0aaaaaaaaaaaaaaaa", vms[1].DiskCID)
	assert.Equal(t, []string{"vol-0aaaaaaaaaaaaaaaa"}, vms[1].DiskCIDs)
	assert.Nil(t, vms[1].Vitals, "a null vitals value stays nil")
	require.NotNil(t, vms[1].Active)
	assert.False(t, *vms[1].Active)
	assert.True(t, vms[1].Ignore)
}

func TestParseVMDetailsLeavesDiskCIDsEmptyWhenThereIsNoDisk(t *testing.T) {
	t.Parallel()

	vms, err := boshapi.ParseVMDetails(`{"job_name":"web","disk_cid":null,"disk_cids":[]}`)
	require.NoError(t, err)
	require.Len(t, vms, 1)
	assert.Empty(t, vms[0].DiskCIDs)
}

func TestParseVMDetailsKeepsANullIndexAsNil(t *testing.T) {
	t.Parallel()

	vms, err := boshapi.ParseVMDetails(readFixture(t, "vm_details_null_index.jsonl"))
	require.NoError(t, err)
	require.Len(t, vms, 1)

	assert.Nil(t, vms[0].Index)
	assert.Nil(t, vms[0].Active)
	assert.Nil(t, vms[0].Vitals)
	assert.Equal(t, "worker", vms[0].JobName)
	assert.Equal(t, "unresponsive agent", vms[0].JobState)
	assert.Equal(t, boshapi.VMStemcell{}, vms[0].Stemcell)
	assert.Empty(t, vms[0].DiskCIDs)
}

func TestParseVMDetailsSkipsBlankLinesAndAcceptsCRLF(t *testing.T) {
	t.Parallel()

	vms, err := boshapi.ParseVMDetails("\n  \r\n{\"job_name\":\"a\"}\r\n\r\n{\"job_name\":\"b\"}\n\n")
	require.NoError(t, err)
	require.Len(t, vms, 2)
	assert.Equal(t, "a", vms[0].JobName)
	assert.Equal(t, "b", vms[1].JobName)
}

func TestParseVMDetailsOfEmptyOutputIsAnEmptyList(t *testing.T) {
	t.Parallel()

	vms, err := boshapi.ParseVMDetails("")
	require.NoError(t, err)
	assert.NotNil(t, vms)
	assert.Empty(t, vms)
}

func TestParseVMDetailsNamesTheLineThatFailsToDecode(t *testing.T) {
	t.Parallel()

	vms, err := boshapi.ParseVMDetails(readFixture(t, "vm_details_bad_line.jsonl"))
	require.Error(t, err)
	assert.Nil(t, vms)

	// The blank second line still counts, so the bad value is on line 4.
	assert.Contains(t, err.Error(), "line 4")
	assert.Contains(t, err.Error(), "VMDetails.index")
	assert.Contains(t, err.Error(), "check that")
	assert.Contains(t, err.Error(), "format=full")
}

func TestParseVMDetailsRejectsLinesThatAreNotOneJSONObject(t *testing.T) {
	t.Parallel()

	for name, output := range map[string]string{
		"truncated":       `{"job_name":"a"` + "\n",
		"two on a line":   `{"job_name":"a"}{"job_name":"b"}`,
		"array":           `[{"job_name":"a"}]`,
		"null":            `null`,
		"plain text":      `Task 12 done`,
		"second line bad": "{\"job_name\":\"a\"}\n{oops",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := boshapi.ParseVMDetails(output)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "line ")
			assert.Contains(t, err.Error(), "check that")
		})
	}
}

func TestParseVMDetailsTrimsALongBadLineInItsError(t *testing.T) {
	t.Parallel()

	long := `{"job_name":"` + repeat("x", 5000)
	_, err := boshapi.ParseVMDetails(long)
	require.Error(t, err)
	assert.Less(t, len(err.Error()), 1000)
	assert.Contains(t, err.Error(), "...")
}

func repeat(s string, n int) string {
	out := make([]byte, 0, len(s)*n)
	for range n {
		out = append(out, s...)
	}

	return string(out)
}

func TestParseVMDetailsReadsALineLongerThan64KiB(t *testing.T) {
	t.Parallel()

	const (
		lineBytes  = 200 * 1024
		bufferSize = 64 * 1024
	)

	long := strings.Repeat("x", lineBytes)
	output := `{"job_name":"big","id":"vm-1","cloud_properties":{"user_data":"` + long + `"}}` + "\n" +
		`{"job_name":"after","id":"vm-2"}` + "\n"

	require.Greater(t, strings.Index(output, "\n"), bufferSize, "the first line must pass a 64 KiB scanner buffer")

	vms, err := boshapi.ParseVMDetails(output)
	require.NoError(t, err)
	require.Len(t, vms, 2, "a line over 64 KiB must not end the output early")

	assert.Equal(t, "big", vms[0].JobName)
	assert.Equal(t, long, cloudProperty(t, vms[0], "user_data"))
	assert.Equal(t, "after", vms[1].JobName, "the line after the long one is still read")
}
