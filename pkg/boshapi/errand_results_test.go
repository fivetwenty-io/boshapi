package boshapi_test

import (
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseErrandResultsReadsObjectsWithNoSeparator(t *testing.T) {
	t.Parallel()

	results, err := boshapi.ParseErrandResults(readFixture(t, "errand_results_two_objects.json"))
	require.NoError(t, err)
	require.Len(t, results, 2)

	zero := 0

	assert.Equal(t, boshapi.ErrandResult{
		Instance:   boshapi.ErrandInstance{Group: "smoke-tests", ID: "0a1b2c3d-4e5f-4a6b-8c7d-9e0f1a2b3c4d"},
		ErrandName: "smoke-tests",
		ExitCode:   &zero,
		Stdout:     "all green\n",
		Logs: boshapi.ErrandLogs{
			BlobstoreID: "b7a6c5d4-e3f2-41a0-9b8c-7d6e5f4a3b2c",
			SHA1:        "da39a3ee5e6b4b0d3255bfef95601890afd80709",
		},
	}, results[0])

	require.NotNil(t, results[1].ExitCode)
	assert.Equal(t, 1, *results[1].ExitCode)
	assert.Equal(t, "check failed: redis unreachable\n", results[1].Stderr)
	assert.Equal(t, "1b2c3d4e-5f6a-4b7c-9d8e-0f1a2b3c4d5e", results[1].Instance.ID)
	assert.Empty(t, results[1].Logs.BlobstoreID, "a null blobstore_id decodes to empty")
	assert.Empty(t, results[1].Logs.SHA1)
}

func TestParseErrandResultsDecodesAMissingExitCodeAsNil(t *testing.T) {
	t.Parallel()

	results, err := boshapi.ParseErrandResults(`{"errand_name":"a","stdout":""}{"errand_name":"b","exit_code":null}`)
	require.NoError(t, err)
	require.Len(t, results, 2)

	assert.Nil(t, results[0].ExitCode, "a missing exit_code key is not 0")
	assert.Nil(t, results[1].ExitCode, "a null exit_code is not 0")
}

func TestParseErrandResultsDecodesAZeroExitCodeAsAPointerToZero(t *testing.T) {
	t.Parallel()

	results, err := boshapi.ParseErrandResults(`{"errand_name":"a","exit_code":0}`)
	require.NoError(t, err)
	require.Len(t, results, 1)
	require.NotNil(t, results[0].ExitCode)
	assert.Equal(t, 0, *results[0].ExitCode)
}

func TestParseErrandResultsReadsObjectsSeparatedByNewlines(t *testing.T) {
	t.Parallel()

	results, err := boshapi.ParseErrandResults(readFixture(t, "errand_results_newline.json"))
	require.NoError(t, err)
	require.Len(t, results, 2)

	assert.Equal(t, "acceptance-tests", results[0].ErrandName)
	assert.Equal(t, "c8b7d6e5-f4a3-42b1-8c9d-6e5f4a3b2c1d", results[0].Logs.BlobstoreID)
	require.NotNil(t, results[1].ExitCode)
	assert.Equal(t, 130, *results[1].ExitCode)
	assert.Equal(t, "interrupted", results[1].Stderr)
}

func TestParseErrandResultsOfEmptyOutputIsAnEmptyList(t *testing.T) {
	t.Parallel()

	for _, output := range []string{"", " \n\t "} {
		results, err := boshapi.ParseErrandResults(output)
		require.NoError(t, err)
		assert.NotNil(t, results)
		assert.Empty(t, results)
	}
}

func TestParseErrandResultsNamesThePositionOfTheValueThatFails(t *testing.T) {
	t.Parallel()

	fixture := readFixture(t, "errand_results_bad_value.json")

	results, err := boshapi.ParseErrandResults(fixture)
	require.Error(t, err)
	assert.Nil(t, results)

	assert.Contains(t, err.Error(), "value 2")
	assert.Contains(t, err.Error(), "byte offset 187")
	assert.Contains(t, err.Error(), "check that")
	assert.Contains(t, err.Error(), "exit_code")
}

func TestParseErrandResultsRejectsOutputThatIsNotAStreamOfObjects(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct{ output, position string }{
		"truncated object":  {`{"exit_code":0,"stdout":"a"`, "value 1"},
		"plain text":        {`skipped - no changes detected`, "value 1"},
		"array":             {`[{"exit_code":0}]`, "value 1"},
		"null":              {`null`, "value 1"},
		"bad second value":  {`{"exit_code":0}{oops`, "value 2"},
		"bad after newline": {"{\"exit_code\":0}\n{\"exit_code\":0}\n[]", "value 3"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := boshapi.ParseErrandResults(tc.output)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.position)
			assert.Contains(t, err.Error(), "byte offset")
			assert.Contains(t, err.Error(), "check that")
		})
	}
}
