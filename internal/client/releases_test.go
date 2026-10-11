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

func TestReleasesClient_List(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/releases", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, []boshapi.Release{
			{
				Name: "cf",
				ReleaseVersions: []boshapi.ReleaseVersion{
					{
						Version:           testVersion10,
						CommitHash:        testCommitHash,
						CurrentlyDeployed: true,
					},
				},
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	releases, err := client.Releases().List(ctx)
	require.NoError(t, err)
	require.Len(t, releases, 1)
	assert.Equal(t, "cf", releases[0].Name)
	require.Len(t, releases[0].ReleaseVersions, 1)
	assert.Equal(t, testVersion10, releases[0].ReleaseVersions[0].Version)
	assert.Equal(t, testCommitHash, releases[0].ReleaseVersions[0].CommitHash)
	assert.True(t, releases[0].ReleaseVersions[0].CurrentlyDeployed)
}

func TestReleasesClient_Get(t *testing.T) {
	t.Parallel()

	// Without a version, the director answers with the release's packages
	// and jobs and a list of version strings.
	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/releases/cf", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeString(t, writer, `{
			"packages": [{"name": "ruby", "sha1": "s1", "version": "v1", "dependencies": ["libyaml"]}],
			"jobs": [{"name": "api", "sha1": "s2", "version": "v2", "packages": ["ruby"]}],
			"versions": ["1.0", "1.1"]
		}`)
	})
	defer cleanup()

	ctx := context.Background()
	release, err := client.Releases().Get(ctx, "cf", nil)
	require.NoError(t, err)
	assert.Equal(t, []string{testVersion10, "1.1"}, release.Versions)
	require.Len(t, release.Packages, 1)
	assert.Equal(t, "ruby", release.Packages[0].Name)
	require.Len(t, release.Jobs, 1)
	assert.Equal(t, "api", release.Jobs[0].Name)
}

func TestReleasesClient_GetWithVersion(t *testing.T) {
	t.Parallel()

	// With a version, the director answers with the version's jobs and
	// packages and no versions list.
	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/releases/cf", req.URL.Path)
		assert.Equal(t, testVersion10, req.URL.Query().Get(versionQueryKey))

		writer.Header().Set("Content-Type", "application/json")
		writeString(t, writer, `{
			"jobs": [{
				"name": "api", "blobstore_id": "b1", "sha1": "s2", "fingerprint": "f2",
				"consumes": [{"name": "db", "type": "database"}],
				"provides": [{"name": "api", "type": "api"}]
			}],
			"packages": [{
				"name": "ruby", "blobstore_id": "b2", "sha1": "s1", "fingerprint": "f1",
				"compiled_packages": [
					{"stemcell": "ubuntu-noble/1.100", "sha1": "c1", "blobstore_id": "cb1"},
					{"stemcell": "ubuntu-noble/1.101", "sha1": "c2", "blobstore_id": "cb2"}
				]
			}]
		}`)
	})
	defer cleanup()

	ctx := context.Background()
	release, err := client.Releases().Get(ctx, "cf", &boshapi.ReleaseGetOptions{Version: testVersion10})
	require.NoError(t, err)
	assert.Empty(t, release.Versions)
	require.Len(t, release.Jobs, 1)
	assert.Equal(t, "f2", release.Jobs[0].Fingerprint)
	assert.Equal(t, "b1", release.Jobs[0].BlobstoreID)
	require.Len(t, release.Jobs[0].Consumes, 1)
	assert.Equal(t, "db", release.Jobs[0].Consumes[0]["name"])
	require.Len(t, release.Jobs[0].Provides, 1)
	assert.Equal(t, "api", release.Jobs[0].Provides[0]["name"])
	require.Len(t, release.Packages, 1)
	assert.Equal(t, "f1", release.Packages[0].Fingerprint)
	assert.Equal(t, "b2", release.Packages[0].BlobstoreID)
	assert.Equal(t, []boshapi.CompiledPackage{
		{Stemcell: "ubuntu-noble/1.100", SHA1: "c1", BlobstoreID: "cb1"},
		{Stemcell: "ubuntu-noble/1.101", SHA1: "c2", BlobstoreID: "cb2"},
	}, release.Packages[0].CompiledPackages)
}

func TestReleasesClient_Upload(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/releases", req.URL.Path)

		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)
		assert.Contains(t, string(body), `"location":"https://example.com/release.tgz"`)
		assert.Contains(t, string(body), `"sha1":"abc123"`)

		writeTaskRedirect(writer, 200)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Releases().Upload(ctx, &boshapi.UploadReleaseOptions{
		URL:  "https://example.com/release.tgz",
		SHA1: "abc123",
	})
	require.NoError(t, err)
	assert.Equal(t, 200, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

// TestReleasesClient_UploadReadsRebaseAndFixFromTheQuery mimics the director,
// which reads rebase and fix only from the query and location and sha1 only
// from the JSON body.
func TestReleasesClient_UploadReadsRebaseAndFixFromTheQuery(t *testing.T) {
	t.Parallel()

	var gotBody map[string]any

	var gotQuery url.Values

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/releases", req.URL.Path)

		gotQuery = req.URL.Query()
		assert.NoError(t, json.NewDecoder(req.Body).Decode(&gotBody))

		writeTaskRedirect(writer, 202)
	})
	defer cleanup()

	_, err := client.Releases().Upload(context.Background(), &boshapi.UploadReleaseOptions{
		URL:    "https://example.com/release.tgz",
		SHA1:   "abc123",
		Rebase: true,
		Fix:    true,
	})
	require.NoError(t, err)
	assert.Equal(t, "true", gotQuery.Get("rebase"))
	assert.Equal(t, "true", gotQuery.Get("fix"))
	assert.Equal(t, map[string]any{"location": "https://example.com/release.tgz", "sha1": "abc123"}, gotBody)
}

func TestReleasesClient_UploadSendsNoQueryByDefault(t *testing.T) {
	t.Parallel()

	var gotQuery url.Values

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		gotQuery = req.URL.Query()

		writeTaskRedirect(writer, 203)
	})
	defer cleanup()

	_, err := client.Releases().Upload(context.Background(), &boshapi.UploadReleaseOptions{URL: "https://example.com/r.tgz"})
	require.NoError(t, err)
	assert.Empty(t, gotQuery)
}

func TestReleasesClient_Delete(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)
		assert.Equal(t, "/releases/cf", req.URL.Path)

		writeTaskRedirect(writer, 201)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Releases().Delete(ctx, "cf", nil)
	require.NoError(t, err)
	assert.Equal(t, 201, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestReleasesClient_DeleteWithOptions(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)
		assert.Equal(t, "/releases/cf", req.URL.Path)
		assert.Equal(t, testVersion10, req.URL.Query().Get(versionQueryKey))
		assert.Equal(t, "true", req.URL.Query().Get("force"))

		writeTaskRedirect(writer, 202)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Releases().Delete(ctx, "cf", &boshapi.DeleteReleaseOptions{Version: testVersion10, Force: true})
	require.NoError(t, err)
	assert.Equal(t, 202, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestReleasesClient_ExportRelease(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/releases/export", req.URL.Path)

		writeTaskRedirect(writer, 203)
	})
	defer cleanup()

	ctx := context.Background()
	task, err := client.Releases().ExportRelease(ctx, &boshapi.ExportReleaseRequest{})
	require.NoError(t, err)
	assert.Equal(t, 203, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestReleasesClient_GetJob(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/jobs", req.URL.Path)
		assert.Equal(t, "router", req.URL.Query().Get("name"))
		assert.Equal(t, "routing", req.URL.Query().Get("release_name"))
		assert.Equal(t, "abc123", req.URL.Query().Get("fingerprint"))

		writer.Header().Set("Content-Type", "application/json")
		writeString(t, writer, `[{"name":"router","fingerprint":"abc123","spec":{"name":"router",`+
			`"templates":{"ctl.erb":"bin/ctl"},"packages":["router"],"properties":{"port":{"default":80}}}}]`)
	})
	defer cleanup()

	job, err := client.Releases().GetJob(context.Background(), "routing", "router", "abc123")
	require.NoError(t, err)

	assert.Equal(t, "router", job.Name)
	assert.Equal(t, "abc123", job.Fingerprint)
	assert.Equal(t, "router", job.Spec["name"])
	assert.Equal(t, []any{"router"}, job.Spec["packages"])
	assert.Equal(t, map[string]any{"ctl.erb": "bin/ctl"}, job.Spec["templates"])
}

func TestReleasesClient_GetJob_EscapesQueryValues(t *testing.T) {
	t.Parallel()

	var gotQuery url.Values

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		gotQuery = req.URL.Query()

		writer.Header().Set("Content-Type", "application/json")
		writeString(t, writer, `[{"name":"a&b","fingerprint":"f=1","spec":{}}]`)
	})
	defer cleanup()

	_, err := client.Releases().GetJob(context.Background(), "r s", "a&b", "f=1")
	require.NoError(t, err)

	assert.Equal(t, "a&b", gotQuery.Get("name"))
	assert.Equal(t, "r s", gotQuery.Get("release_name"))
	assert.Equal(t, "f=1", gotQuery.Get("fingerprint"))
}

func TestReleasesClient_GetJob_NotFound(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNotFound)
	})
	defer cleanup()

	_, err := client.Releases().GetJob(context.Background(), "routing", "router", "abc123")
	require.Error(t, err)

	var notFound *boshapi.ReleaseJobNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, "routing", notFound.Release)
	assert.Equal(t, "router", notFound.Name)
	assert.Equal(t, "abc123", notFound.Fingerprint)
	assert.Contains(t, notFound.Error(), `"router"`)
	assert.Contains(t, notFound.Error(), `"abc123"`)
	assert.Contains(t, notFound.Error(), `"routing"`)
	assert.Contains(t, err.Error(), `"abc123"`)
	assert.True(t, boshapi.IsNotFound(err))
	assert.ErrorIs(t, err, boshapi.ErrNotFound)
}

func TestReleasesClient_GetJob_RequiresAllThreeSelectors(t *testing.T) {
	t.Parallel()

	var hits int

	client, cleanup := setupTestClient(t, func(http.ResponseWriter, *http.Request) {
		hits++
	})
	defer cleanup()

	for _, args := range [][3]string{{"", "router", "abc"}, {"routing", "", "abc"}, {"routing", "router", ""}} {
		_, err := client.Releases().GetJob(context.Background(), args[0], args[1], args[2])
		require.ErrorIs(t, err, boshapi.ErrJobSelectorRequired, "args %v", args)
	}

	assert.Zero(t, hits, "the director answers 400 without all three, so nothing is sent")
}

func TestReleasesClient_GetJob_EmptyAnswerIsAParseError(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writeString(t, writer, `[]`)
	})
	defer cleanup()

	_, err := client.Releases().GetJob(context.Background(), "routing", "router", "abc123")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "parsing job")
}

func TestReleasesClient_GetJob_OtherErrorIsAPIError(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusForbidden)
	})
	defer cleanup()

	_, err := client.Releases().GetJob(context.Background(), "routing", "router", "abc123")
	require.Error(t, err)

	var notFound *boshapi.ReleaseJobNotFoundError
	assert.NotErrorAs(t, err, &notFound)

	var apiErr *boshapi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusForbidden, apiErr.StatusCode)
}

// TestReleasesClient_UploadFile mimics what bosh-cli sends and the director's
// nginx accepts: a raw tarball with the application/x-compressed type and the
// size in Content-Length, with rebase and fix in the query.
func TestReleasesClient_UploadFile(t *testing.T) {
	t.Parallel()

	tarball := bytes.Repeat([]byte("release"), 500)

	var (
		got     []byte
		headers http.Header
		query   url.Values
		length  int64
	)

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/releases", req.URL.Path)

		headers, query, length = req.Header, req.URL.Query(), req.ContentLength

		var err error

		got, err = io.ReadAll(req.Body)
		assert.NoError(t, err)

		writeTaskRedirect(writer, 210)
	})
	defer cleanup()

	task, err := client.Releases().UploadFile(context.Background(), &boshapi.UploadReleaseFileOptions{
		Body:   bytes.NewReader(tarball),
		Size:   int64(len(tarball)),
		Rebase: true,
		Fix:    true,
	})
	require.NoError(t, err)
	assert.Equal(t, 210, task.ID)
	assert.Equal(t, taskStateQueued, task.State)

	assert.Equal(t, "application/x-compressed", headers.Get("Content-Type"))
	assert.EqualValues(t, len(tarball), length)
	assert.Equal(t, tarball, got)
	assert.Equal(t, "true", query.Get("rebase"))
	assert.Equal(t, "true", query.Get("fix"))
	assert.NotContains(t, query, "sha1")
}

func TestReleasesClient_UploadFileSendsNoQueryByDefault(t *testing.T) {
	t.Parallel()

	var gotQuery url.Values

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		gotQuery = req.URL.Query()

		_, _ = io.Copy(io.Discard, req.Body)

		writeTaskRedirect(writer, 211)
	})
	defer cleanup()

	_, err := client.Releases().UploadFile(context.Background(), &boshapi.UploadReleaseFileOptions{
		Body: strings.NewReader("tarball"),
		Size: int64(len("tarball")),
	})
	require.NoError(t, err)
	assert.Empty(t, gotQuery)
}

func TestReleasesClient_UploadFileRefusesAnUnusableBody(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		writeTaskRedirect(writer, 212)
	})
	defer cleanup()

	tests := map[string]*boshapi.UploadReleaseFileOptions{
		"no options":    nil,
		"no reader":     {Size: 10},
		"zero size":     {Body: strings.NewReader("x")},
		"negative size": {Body: strings.NewReader("x"), Size: -5},
	}

	for name, opts := range tests {
		_, err := client.Releases().UploadFile(context.Background(), opts)
		require.ErrorIs(t, err, boshapi.ErrUploadFileInvalid, name)
	}

	assert.Zero(t, hits.Load(), "nothing should have been sent")
}

// TestReleasesClient_UploadFileIsSentOnceWhateverFails pins the client's
// retry layer for a streamed body, with retries switched on. The answered
// statuses pin the rule that a mutation the director saw is never resent,
// and the refused dial pins the rule that a streamed body is never retried.
func TestReleasesClient_UploadFileIsSentOnceWhateverFails(t *testing.T) {
	t.Parallel()

	for _, status := range []int{http.StatusServiceUnavailable, http.StatusBadGateway, http.StatusTooManyRequests} {
		var hits atomic.Int32

		client, cleanup := setupRetryingTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
			hits.Add(1)

			_, _ = io.Copy(io.Discard, req.Body)

			writer.WriteHeader(status)
		})

		_, err := client.Releases().UploadFile(context.Background(), &boshapi.UploadReleaseFileOptions{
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

	_, err := unreachableRetryingClient(t).Releases().UploadFile(context.Background(), &boshapi.UploadReleaseFileOptions{
		Body: source,
		Size: int64(len("tarball")),
	})
	assertUploadWasOneUnsentAttempt(t, err, source)
}

func TestReleasesClient_UploadFileDirectorErrorNamesTheUpload(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)

		writer.WriteHeader(http.StatusBadRequest)
		writeString(t, writer, `{"code": 30001, "description": "Release is invalid"}`)
	})
	defer cleanup()

	_, err := client.Releases().UploadFile(context.Background(), &boshapi.UploadReleaseFileOptions{
		Body: strings.NewReader("tarball"),
		Size: int64(len("tarball")),
	})
	require.ErrorContains(t, err, "uploading release file")

	var apiErr *boshapi.APIError

	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, 30001, apiErr.Code)
}

func TestReleasesClient_UploadFileWithoutATaskRedirectIsATaskAnswerError(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)

		writer.WriteHeader(http.StatusOK)
	})
	defer cleanup()

	_, err := client.Releases().UploadFile(context.Background(), &boshapi.UploadReleaseFileOptions{
		Body: strings.NewReader("tarball"),
		Size: int64(len("tarball")),
	})

	var answerErr *boshapi.TaskAnswerError

	require.ErrorAs(t, err, &answerErr)
	assert.Equal(t, "/releases", answerErr.Path)
}

func TestReleasesClient_UploadRefusesMissingLocation(t *testing.T) {
	t.Parallel()

	var requests atomic.Int32

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		requests.Add(1)

		writeTaskRedirect(writer, 203)
	})
	defer cleanup()

	cases := map[string]*boshapi.UploadReleaseOptions{
		"nil options": nil,
		"empty URL":   {SHA1: "abc", Fix: true},
	}

	for name, opts := range cases {
		task, err := client.Releases().Upload(context.Background(), opts)
		require.ErrorIs(t, err, boshapi.ErrUploadLocationRequired, name)
		assert.Nil(t, task, name)
	}

	assert.Zero(t, requests.Load(), "the director queues a task that fails later, so nothing may be sent")
}

func TestReleasesClient_ExportReleaseRejectsANilRequestBeforeSending(t *testing.T) {
	t.Parallel()

	var requests atomic.Int32

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		writeTaskRedirect(writer, 204)
	})
	defer cleanup()

	task, err := client.Releases().ExportRelease(context.Background(), nil)
	require.ErrorIs(t, err, boshapi.ErrExportRequestRequired)
	assert.Nil(t, task)
	assert.EqualValues(t, 0, requests.Load())
}
