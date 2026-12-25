package boshapi_test

import (
	"encoding/json"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ScanAndFix builds the jobs object itself, so nothing should encode
// ScanAndFixRequest or ScanAndFixJob into the director's format. A caller who
// encodes them anyway gets the Go field names. If a JSON tag came back, the
// output would use its lowercase name and look like a wire format that is
// never sent.
func TestScanAndFixTypesEncodeWithTheirGoFieldNames(t *testing.T) {
	t.Parallel()

	encoded, err := json.Marshal(boshapi.ScanAndFixRequest{ //nolint:musttag // the missing tags are what this test checks
		Jobs: []boshapi.ScanAndFixJob{{Name: "web", Instances: []string{"0"}}},
	})
	require.NoError(t, err)
	assert.JSONEq(t, `{"Jobs":[{"Name":"web","Instances":["0"]}]}`, string(encoded))
}
