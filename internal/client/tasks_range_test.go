package client_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	. "github.com/fivetwenty-io/boshapi/internal/client"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	rangeTestOutputPath = "/tasks/42/output"
	contentRangeHeader  = "Content-Range"
	rangeTestToken      = "token"
)

// rangeAnswer answers a task-output request with the given status, headers,
// and body, and checks the request on the way.
func rangeAnswer(t *testing.T, status int, headers map[string]string, body string) http.HandlerFunc {
	t.Helper()

	return func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, rangeTestOutputPath, req.URL.Path)

		for key, value := range headers {
			writer.Header().Set(key, value)
		}

		writer.WriteHeader(status)
		writeString(t, writer, body)
	}
}

func TestGetOutputRangeReadsAHonoredRange(t *testing.T) {
	t.Parallel()

	handler := func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "bytes=10-19", req.Header.Get("Range"))
		assert.Equal(t, "event", req.URL.Query().Get("type"))

		writer.Header().Set(contentRangeHeader, "bytes 10-19/1234")
		writer.WriteHeader(http.StatusPartialContent)
		writeString(t, writer, "0123456789")
	}

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	got, err := client.Tasks().GetOutputRange(context.Background(), 42, &boshapi.TaskOutputOptions{Type: "event"}, 10, 19)
	require.NoError(t, err)
	assert.Equal(t, &boshapi.TaskOutputRange{Data: []byte("0123456789"), From: 10, Total: 1234, Honored: true}, got)
}

func TestGetOutputRangeWithNilOptionsSendsNoType(t *testing.T) {
	t.Parallel()

	handler := func(writer http.ResponseWriter, req *http.Request) {
		assert.Empty(t, req.URL.RawQuery)
		assert.Equal(t, "bytes=0-4", req.Header.Get("Range"))

		writer.Header().Set(contentRangeHeader, "bytes 0-4/5")
		writer.WriteHeader(http.StatusPartialContent)
		writeString(t, writer, "hello")
	}

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	got, err := client.Tasks().GetOutputRange(context.Background(), 42, nil, 0, 4)
	require.NoError(t, err)
	assert.Equal(t, "hello", string(got.Data))
	assert.Equal(t, int64(5), got.Total)
}

func TestGetOutputRangeReportsAnUnknownTotal(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, rangeAnswer(t, http.StatusPartialContent,
		map[string]string{contentRangeHeader: "bytes 0-2/*"}, "abc"))
	defer cleanup()

	got, err := client.Tasks().GetOutputRange(context.Background(), 42, nil, 0, 2)
	require.NoError(t, err)
	assert.True(t, got.Honored)
	assert.Equal(t, int64(-1), got.Total)
}

func TestGetOutputRangeReportsARangeTheDirectorIgnored(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		status int
		body   string
		total  int64
	}{
		"the whole output in a 200": {status: http.StatusOK, body: "the whole log", total: 13},
		"no output in a 204":        {status: http.StatusNoContent, body: "", total: 0},
	}

	for name, test := range tests {
		client, cleanup := setupTestClient(t, rangeAnswer(t, test.status, nil, test.body))

		got, err := client.Tasks().GetOutputRange(context.Background(), 42, nil, 5, 9)
		require.NoError(t, err, name)
		assert.False(t, got.Honored, name)
		assert.Equal(t, test.body, string(got.Data), name, "the data is the whole answer, from byte zero")
		assert.Zero(t, got.From, name)
		assert.Equal(t, test.total, got.Total, name)

		cleanup()
	}
}

func TestGetOutputRangePastTheEndIsAnEmptyHonoredRange(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, rangeAnswer(t, http.StatusRequestedRangeNotSatisfiable,
		map[string]string{contentRangeHeader: "bytes */500"}, "Byte range unsatisfiable"))
	defer cleanup()

	got, err := client.Tasks().GetOutputRange(context.Background(), 42, nil, 500, 999)
	require.NoError(t, err)
	assert.Empty(t, got.Data)
	assert.Equal(t, int64(500), got.From)
	assert.Equal(t, int64(500), got.Total)
	assert.True(t, got.Honored, "the director read the range and found it past the end")
}

func TestGetOutputRangeKeepsAnUnreadable416AnError(t *testing.T) {
	t.Parallel()

	tests := map[string]map[string]string{
		"no Content-Range": nil,
		"a bad one":        {contentRangeHeader: "bytes */lots"},
	}

	for name, headers := range tests {
		client, cleanup := setupTestClient(t, rangeAnswer(t, http.StatusRequestedRangeNotSatisfiable, headers, "no"))

		_, err := client.Tasks().GetOutputRange(context.Background(), 42, nil, 5, 9)

		var apiErr *boshapi.APIError

		require.ErrorAs(t, err, &apiErr, name)
		assert.Equal(t, http.StatusRequestedRangeNotSatisfiable, apiErr.StatusCode, name)

		cleanup()
	}
}

func TestGetOutputRangeRefusesAnAnswerItCannotTrust(t *testing.T) {
	t.Parallel()

	tests := map[string]map[string]string{
		"no Content-Range":          nil,
		"an unparseable one":        {contentRangeHeader: "items 0-4/5"},
		"a start that is not asked": {contentRangeHeader: "bytes 3-7/50"},
		"a body of another length":  {contentRangeHeader: "bytes 0-8/50"},
		"an end before the start":   {contentRangeHeader: "bytes 4-0/50"},
		"a total below the end":     {contentRangeHeader: "bytes 0-4/3"},
	}

	for name, headers := range tests {
		client, cleanup := setupTestClient(t, rangeAnswer(t, http.StatusPartialContent, headers, "01234"))

		_, err := client.Tasks().GetOutputRange(context.Background(), 42, nil, 0, 4)
		require.ErrorIs(t, err, boshapi.ErrContentRangeInvalid, name)

		cleanup()
	}
}

func TestGetOutputRangeRefusesABadRangeBeforeSendingAnything(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer server.Close()

	client, err := New(context.Background(), &boshapi.Config{DirectorURL: server.URL, AccessToken: rangeTestToken})
	require.NoError(t, err)

	for name, bounds := range map[string][2]int64{
		"a negative start": {-1, 5},
		"an end before it": {10, 9},
	} {
		_, err := client.Tasks().GetOutputRange(context.Background(), 42, nil, bounds[0], bounds[1])
		require.ErrorIs(t, err, boshapi.ErrOutputRangeInvalid, name)
	}

	assert.Zero(t, hits.Load())
}

func TestGetOutputRangeNamesTheTaskInAnError(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, rangeAnswer(t, http.StatusNotFound,
		map[string]string{"Content-Type": "application/json"}, `{"code":10000,"description":"Task 'x' not found"}`))
	defer cleanup()

	_, err := client.Tasks().GetOutputRange(context.Background(), 42, nil, 0, 9)

	var apiErr *boshapi.APIError

	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
	assert.Contains(t, err.Error(), "task 42")
}

func TestGetOutputRangeUnderMaxResponseBytesRefusesAnIgnoredRangeThatIsTooLarge(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(rangeAnswer(t, http.StatusOK, nil, strings.Repeat("log line\n", 100)))
	defer server.Close()

	client, err := New(context.Background(), &boshapi.Config{
		DirectorURL: server.URL, AccessToken: rangeTestToken, MaxResponseBytes: 256,
	})
	require.NoError(t, err)

	_, err = client.Tasks().GetOutputRange(context.Background(), 42, nil, 0, 99)

	var tooLarge *boshapi.ResponseTooLargeError

	require.ErrorAs(t, err, &tooLarge)
	assert.Equal(t, int64(256), tooLarge.Limit)
}
