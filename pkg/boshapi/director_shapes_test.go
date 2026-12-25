package boshapi_test

import (
	"errors"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseSSHResultsRefusesNull(t *testing.T) {
	t.Parallel()

	results, err := boshapi.ParseSSHResults(" null\n")
	require.Error(t, err)
	assert.Nil(t, results)
	assert.Contains(t, err.Error(), "null")
}

// The director stores the context ID only on the tasks of these requests.
func TestContextIDLookupIsPromisedOnlyWhereTheDirectorRecordsIt(t *testing.T) {
	t.Parallel()

	recorded := []struct{ method, path string }{
		{"POST", "/deployments"},
		{"DELETE", "/deployments/cf"},
		{"PUT", "/deployments/cf/jobs/web"},
		{"PUT", "/deployments/cf/jobs/*/*"},
		{"POST", "/deployments/cf/instance_groups/web/0/actions/stop"},
		{"POST", "/deployments/cf/errands/smoke/runs"},
	}
	unrecorded := []struct{ method, path string }{
		{"POST", "/releases"},
		{"DELETE", "/releases/nats"},
		{"POST", "/stemcells"},
		{"POST", "/deployments/cf/snapshots"},
		{"DELETE", "/deployments/cf/snapshots"},
		{"PUT", "/deployments/cf/problems"},
		{"POST", "/deployments/cf/scans"},
		{"POST", "/deployments/cf/ssh"},
		{"POST", "/deployments/cf/jobs/web/0/snapshots"},
		{"GET", "/deployments/cf/jobs/web/0/logs"},
		{"GET", "/deployments/cf/instances"},
		{"POST", "/cleanup"},
		{"DELETE", "/vms/i-1"},
		{"POST", "/configs"},
	}

	messages := func(method, path, contextID string) []error {
		return []error{
			&boshapi.TransportError{
				Method: method, Path: path, ContextID: contextID, Sent: true, Mutation: true, Err: errors.New("EOF"),
			},
			&boshapi.RedirectError{Method: method, Path: path, ContextID: contextID, Status: 307, Mutation: true},
			&boshapi.TaskAnswerError{Method: method, Path: path, ContextID: contextID, Status: 200},
		}
	}

	const lookup = "Look for a director task with context ID ctx-1 before you send it again"

	for _, route := range recorded {
		for _, err := range messages(route.method, route.path, "ctx-1") {
			assert.Contains(t, err.Error(), lookup, "%s %s: %T", route.method, route.path, err)
			assert.NotContains(t, err.Error(), "Verbose: 2", "%s %s: %T", route.method, route.path, err)
		}
	}

	for _, route := range unrecorded {
		for _, contextID := range []string{"ctx-1", ""} {
			for _, err := range messages(route.method, route.path, contextID) {
				assert.NotContains(t, err.Error(), "task with context ID", "%s %s: %T", route.method, route.path, err)
				assert.Contains(t, err.Error(), "compare the recent tasks by description and time",
					"%s %s: %T", route.method, route.path, err)
				assert.Contains(t, err.Error(), "Verbose: 2", "%s %s: %T", route.method, route.path, err)
			}
		}
	}
}
