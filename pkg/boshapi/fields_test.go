package boshapi_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func hasField(value any, name string) bool {
	_, found := reflect.TypeOf(value).FieldByName(name)

	return found
}

func TestInstanceAndVMDetailsHaveNoPerInstanceResurrectionFlag(t *testing.T) {
	t.Parallel()

	// The director dropped the per-instance column, so no instance or VM
	// answer carries the flag. Resurrection().Get reports the global state.
	assert.False(t, hasField(boshapi.Instance{}, "ResurrectionPaused"))
	assert.False(t, hasField(boshapi.VMDetails{}, "ResurrectionPaused"))
}

func TestReleaseDetailHasNoName(t *testing.T) {
	t.Parallel()

	// GET /releases/<name> answers packages, jobs, and versions and never
	// the name, so a Name field could only ever be empty.
	assert.False(t, hasField(boshapi.ReleaseDetail{}, "Name"))
}

func TestCloudAndRuntimeUpdateOptionsHaveNoExpectedLatestID(t *testing.T) {
	t.Parallel()

	// Only the generic configs route takes expected_latest_id. A field the
	// cloud and runtime routes never read would let a caller believe a
	// concurrent update was guarded when it was not.
	assert.False(t, hasField(boshapi.UpdateCloudConfigOptions{}, "ExpectedLatestID"))
	assert.False(t, hasField(boshapi.UpdateRuntimeConfigOptions{}, "ExpectedLatestID"))
}

func TestCleanupConfigHasOnlyTheOptionsTheDirectorReads(t *testing.T) {
	t.Parallel()

	// The director reads remove_all and keep_orphaned_disks. It deletes
	// orphaned VMs and networks whatever a caller asks, so options for
	// keeping them would promise a safety that does not exist.
	assert.True(t, hasField(boshapi.CleanupConfig{}, "RemoveAll"))
	assert.True(t, hasField(boshapi.CleanupConfig{}, "KeepOrphanedDisks"))
	assert.False(t, hasField(boshapi.CleanupConfig{}, "KeepOrphanedVMs"))
	assert.False(t, hasField(boshapi.CleanupConfig{}, "KeepOrphanedNetworks"))
}

func TestCleanupDryRunOptionsCarryNoJSONTags(t *testing.T) {
	t.Parallel()

	// Both options travel in the query string and nothing is sent as a body,
	// so a tag would describe a document that is never built.
	encoded, err := json.Marshal(boshapi.CleanupDryRunOptions{RemoveAll: true, KeepOrphanedDisks: true})
	require.NoError(t, err)
	assert.JSONEq(t, `{}`, string(encoded))
}
