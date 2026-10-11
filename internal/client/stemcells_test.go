package client_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStemcellsClient_List(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/stemcells", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`[
			{
				"name": "bosh-warden-boshlite-ubuntu-jammy-go_agent",
				"operating_system": "ubuntu-jammy",
				"version": "1.100",
				"cid": "sc-123",
				"cpi": "warden",
				"deployments": [{"name": "cf"}],
				"api_version": 3,
				"id": 9
			},
			{
				"name": "bosh-warden-boshlite-ubuntu-jammy-go_agent",
				"operating_system": "ubuntu-jammy",
				"version": "1.99",
				"cid": "sc-122",
				"cpi": "",
				"deployments": [],
				"api_version": null,
				"id": 8
			}
		]`))
	})
	defer cleanup()

	ctx := context.Background()
	stemcells, err := client.Stemcells().List(ctx)
	require.NoError(t, err)
	require.Len(t, stemcells, 2)

	assert.Equal(t, "bosh-warden-boshlite-ubuntu-jammy-go_agent", stemcells[0].Name)
	assert.Equal(t, "ubuntu-jammy", stemcells[0].OperatingSystem)
	assert.Equal(t, "1.100", stemcells[0].Version)
	assert.Equal(t, "sc-123", stemcells[0].CID)
	assert.Equal(t, 9, stemcells[0].ID)
	assert.Equal(t, 3, stemcells[0].APIVersion)
	assert.True(t, stemcells[0].IsInUse())

	assert.Equal(t, 8, stemcells[1].ID)
	assert.False(t, stemcells[1].IsInUse())
}

func TestStemcellsClient_Upload(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/stemcells", req.URL.Path)

		writeTaskRedirect(writer, 50)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Stemcells().Upload(ctx, &boshapi.UploadStemcellOptions{
		URL: "https://example.com/stemcell.tgz",
	})
	require.NoError(t, err)

	assert.Equal(t, 50, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

// TestStemcellsClient_UploadReadsFixFromTheQuery mimics the director, which
// reads fix only from the query and location and sha1 only from the body.
func TestStemcellsClient_UploadReadsFixFromTheQuery(t *testing.T) {
	t.Parallel()

	var gotBody map[string]any

	var gotQuery url.Values

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/stemcells", req.URL.Path)

		gotQuery = req.URL.Query()
		assert.NoError(t, json.NewDecoder(req.Body).Decode(&gotBody))

		writeTaskRedirect(writer, 52)
	})
	defer cleanup()

	_, err := client.Stemcells().Upload(context.Background(), &boshapi.UploadStemcellOptions{
		URL:  "https://example.com/stemcell.tgz",
		SHA1: "abc123",
		Fix:  true,
	})
	require.NoError(t, err)
	assert.Equal(t, "true", gotQuery.Get("fix"))
	assert.Equal(t, map[string]any{"location": "https://example.com/stemcell.tgz", "sha1": "abc123"}, gotBody)
}

func TestStemcellsClient_UploadSendsNoFixByDefault(t *testing.T) {
	t.Parallel()

	var gotQuery url.Values

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		gotQuery = req.URL.Query()

		writeTaskRedirect(writer, 53)
	})
	defer cleanup()

	_, err := client.Stemcells().Upload(context.Background(), &boshapi.UploadStemcellOptions{URL: "https://example.com/s.tgz"})
	require.NoError(t, err)
	assert.NotContains(t, gotQuery, "fix")
}

func TestStemcellsClient_Delete(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)
		assert.Equal(t, "/stemcells/ubuntu/1.100", req.URL.Path)

		writeTaskRedirect(writer, 51)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Stemcells().Delete(ctx, "ubuntu", "1.100", nil)
	require.NoError(t, err)

	assert.Equal(t, 51, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestStemcellUploadsClient_CheckUploadNeeded(t *testing.T) {
	t.Parallel()

	var gotBody map[string]any

	// The director requires the name and version inside a stemcell object
	// and answers 400 for any other shape.
	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/stemcell_uploads", req.URL.Path)
		assert.NoError(t, json.NewDecoder(req.Body).Decode(&gotBody))

		stemcell, ok := gotBody["stemcell"].(map[string]any)
		if !ok || stemcell["name"] == nil || stemcell["version"] == nil {
			writer.WriteHeader(http.StatusBadRequest)

			return
		}

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.StemcellUploadNeeded{
			Needed: true,
		})
	})
	defer cleanup()

	ctx := context.Background()
	needed, err := client.StemcellUploads().CheckUploadNeeded(ctx,
		"bosh-warden-boshlite-ubuntu-jammy-go_agent",
		"1.100",
	)
	require.NoError(t, err)

	assert.True(t, needed)
	assert.Equal(t, map[string]any{
		"stemcell": map[string]any{
			"name":    "bosh-warden-boshlite-ubuntu-jammy-go_agent",
			"version": "1.100",
		},
	}, gotBody)
}

// TestStemcellsClient_UploadFile mimics what bosh-cli sends and the director's
// nginx accepts: a raw tarball with the application/x-compressed type and the
// size in Content-Length, with fix in the query.
func TestStemcellsClient_UploadFile(t *testing.T) {
	t.Parallel()

	tarball := bytes.Repeat([]byte("stemcell"), 500)

	var (
		got     []byte
		headers http.Header
		query   url.Values
		length  int64
	)

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/stemcells", req.URL.Path)

		headers, query, length = req.Header, req.URL.Query(), req.ContentLength

		var err error

		got, err = io.ReadAll(req.Body)
		assert.NoError(t, err)

		writeTaskRedirect(writer, 220)
	})
	defer cleanup()

	task, err := client.Stemcells().UploadFile(context.Background(), &boshapi.UploadStemcellFileOptions{
		Body: bytes.NewReader(tarball),
		Size: int64(len(tarball)),
		Fix:  true,
	})
	require.NoError(t, err)
	assert.Equal(t, 220, task.ID)
	assert.Equal(t, taskStateQueued, task.State)

	assert.Equal(t, "application/x-compressed", headers.Get("Content-Type"))
	assert.EqualValues(t, len(tarball), length)
	assert.Equal(t, tarball, got)
	assert.Equal(t, "true", query.Get("fix"))
}

func TestStemcellsClient_UploadFileSendsNoFixByDefault(t *testing.T) {
	t.Parallel()

	var gotQuery url.Values

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		gotQuery = req.URL.Query()

		_, _ = io.Copy(io.Discard, req.Body)

		writeTaskRedirect(writer, 221)
	})
	defer cleanup()

	_, err := client.Stemcells().UploadFile(context.Background(), &boshapi.UploadStemcellFileOptions{
		Body: strings.NewReader("tarball"),
		Size: int64(len("tarball")),
	})
	require.NoError(t, err)
	assert.Empty(t, gotQuery)
}

func TestStemcellsClient_UploadFileRefusesAnUnusableBody(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		writeTaskRedirect(writer, 222)
	})
	defer cleanup()

	tests := map[string]*boshapi.UploadStemcellFileOptions{
		"no options":    nil,
		"no reader":     {Size: 10},
		"zero size":     {Body: strings.NewReader("x")},
		"negative size": {Body: strings.NewReader("x"), Size: -5},
	}

	for name, opts := range tests {
		_, err := client.Stemcells().UploadFile(context.Background(), opts)
		require.ErrorIs(t, err, boshapi.ErrUploadFileInvalid, name)
	}

	assert.Zero(t, hits.Load(), "nothing should have been sent")
}

// TestStemcellsClient_UploadFileIsSentOnceWhateverFails pins the client's
// retry layer for a streamed body, with retries switched on. The answered
// statuses pin the rule that a mutation the director saw is never resent,
// and the refused dial pins the rule that a streamed body is never retried.
func TestStemcellsClient_UploadFileIsSentOnceWhateverFails(t *testing.T) {
	t.Parallel()

	for _, status := range []int{http.StatusServiceUnavailable, http.StatusBadGateway, http.StatusTooManyRequests} {
		var hits atomic.Int32

		client, cleanup := setupRetryingTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
			hits.Add(1)

			_, _ = io.Copy(io.Discard, req.Body)

			writer.WriteHeader(status)
		})

		_, err := client.Stemcells().UploadFile(context.Background(), &boshapi.UploadStemcellFileOptions{
			Body: strings.NewReader("tarball"),
			Size: int64(len("tarball")),
		})
		cleanup()

		var apiErr *boshapi.APIError

		require.ErrorAs(t, err, &apiErr, "status %d", status)
		assert.Equal(t, status, apiErr.StatusCode)
		assert.True(t, apiErr.Mutation)
		assert.EqualValues(t, 1, hits.Load(), "status %d: the upload was sent more than once", status)
	}

	source := &countingReader{reader: strings.NewReader("tarball")}

	_, err := unreachableRetryingClient(t).Stemcells().UploadFile(context.Background(), &boshapi.UploadStemcellFileOptions{
		Body: source,
		Size: int64(len("tarball")),
	})
	assertUploadWasOneUnsentAttempt(t, err, source)
}

func TestStemcellsClient_UploadFileDirectorErrorNamesTheUpload(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)

		writer.WriteHeader(http.StatusBadRequest)
		writeString(t, writer, `{"code": 50002, "description": "Stemcell is invalid"}`)
	})
	defer cleanup()

	_, err := client.Stemcells().UploadFile(context.Background(), &boshapi.UploadStemcellFileOptions{
		Body: strings.NewReader("tarball"),
		Size: int64(len("tarball")),
	})
	require.ErrorContains(t, err, "uploading stemcell file")

	var apiErr *boshapi.APIError

	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, 50002, apiErr.Code)
}

func TestStemcellsClient_UploadFileWithoutATaskRedirectIsATaskAnswerError(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)

		writer.WriteHeader(http.StatusOK)
	})
	defer cleanup()

	_, err := client.Stemcells().UploadFile(context.Background(), &boshapi.UploadStemcellFileOptions{
		Body: strings.NewReader("tarball"),
		Size: int64(len("tarball")),
	})

	var answerErr *boshapi.TaskAnswerError

	require.ErrorAs(t, err, &answerErr)
	assert.Equal(t, "/stemcells", answerErr.Path)
}

func TestStemcellsClient_UploadRefusesMissingLocation(t *testing.T) {
	t.Parallel()

	var requests atomic.Int32

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		requests.Add(1)

		writeTaskRedirect(writer, 203)
	})
	defer cleanup()

	cases := map[string]*boshapi.UploadStemcellOptions{
		"nil options": nil,
		"empty URL":   {SHA1: "abc", Fix: true},
	}

	for name, opts := range cases {
		task, err := client.Stemcells().Upload(context.Background(), opts)
		require.ErrorIs(t, err, boshapi.ErrUploadLocationRequired, name)
		assert.Nil(t, task, name)
	}

	assert.Zero(t, requests.Load(), "the director queues a task that fails later, so nothing may be sent")
}
