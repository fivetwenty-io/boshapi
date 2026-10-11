package http_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fivetwenty-io/boshapi/internal/auth"
	boshhttp "github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClient_Get_Success(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/test", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeString(t, writer, `{"key":"value"}`)
	}))
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)
	ctx := context.Background()

	resp, err := client.Get(ctx, "/test", nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var result map[string]string
	err = json.Unmarshal(resp.Body, &result)
	require.NoError(t, err)
	assert.Equal(t, "value", result["key"])
}

func TestClient_Post_JSON(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "application/json", req.Header.Get("Content-Type"))

		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)

		defer func() {
			assert.NoError(t, req.Body.Close())
		}()

		var payload map[string]interface{}
		err = json.Unmarshal(body, &payload)
		assert.NoError(t, err, "request body should be valid JSON")

		writer.WriteHeader(http.StatusCreated)
		writeString(t, writer, `{}`)
	}))
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)
	ctx := context.Background()

	payload := map[string]string{"name": "test"}
	resp, err := client.Post(ctx, "/resource", payload)
	require.NoError(t, err)
	assert.Equal(t, http.StatusCreated, resp.StatusCode)
}

func TestClient_PostYAML(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "text/yaml", req.Header.Get("Content-Type"))

		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)

		defer func() {
			assert.NoError(t, req.Body.Close())
		}()

		assert.Equal(t, "name: cf", string(body))

		writer.WriteHeader(http.StatusOK)
		writeString(t, writer, `{}`)
	}))
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)
	ctx := context.Background()

	resp, err := client.PostYAML(ctx, "/configs", "name: cf", nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestClient_Put(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPut, req.Method)

		writer.WriteHeader(http.StatusOK)
		writeString(t, writer, `{}`)
	}))
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)
	ctx := context.Background()

	resp, err := client.Put(ctx, "/resource/1", map[string]bool{"updated": true})
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestClient_Delete(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)

		writer.WriteHeader(http.StatusOK)
		writeString(t, writer, `{}`)
	}))
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)
	ctx := context.Background()

	resp, err := client.Delete(ctx, "/resource/1")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestClient_TaskRedirect(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/deployments", func(writer http.ResponseWriter, req *http.Request) {
		writer.Header().Set("Location", "/tasks/42")
		writer.WriteHeader(http.StatusFound)
	})
	mux.HandleFunc("/tasks/42", func(http.ResponseWriter, *http.Request) {
		t.Error("the task ID comes from Location, so /tasks/42 is never requested")
	})

	server := httptest.NewServer(mux)
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)
	ctx := context.Background()

	resp, err := client.PostYAML(ctx, "/deployments", "name: cf", nil)
	require.NoError(t, err)

	require.NotNil(t, resp.Task)
	assert.Equal(t, 42, resp.Task.ID)
	assert.Equal(t, "queued", resp.Task.State)
}

func TestClient_ErrorParsing(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusNotFound)
		writeString(t, writer, `{"code":20000,"description":"Director not found"}`)
	}))
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)
	ctx := context.Background()

	_, err := client.Get(ctx, "/missing", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Director not found")
}

func TestClient_AuthHeader_Bearer(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		authHeader := req.Header.Get("Authorization")
		assert.Equal(t, "Bearer test-bearer-token", authHeader)

		writer.WriteHeader(http.StatusOK)
		writeString(t, writer, `{}`)
	}))
	defer server.Close()

	client := boshhttp.NewClient(server.URL, auth.Fixed(auth.Credentials{Tokens: auth.StaticToken("test-bearer-token")}))
	ctx := context.Background()

	resp, err := client.Get(ctx, "/info", nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestClient_BasicAuth(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		user, pass, ok := req.BasicAuth()
		assert.True(t, ok, "Basic auth should be present")
		assert.Equal(t, "user", user)
		assert.Equal(t, "pass", pass)

		writer.WriteHeader(http.StatusOK)
		writeString(t, writer, `{}`)
	}))
	defer server.Close()

	client := boshhttp.NewClient(server.URL, auth.Fixed(auth.Credentials{Username: "user", Password: "pass"}))
	ctx := context.Background()

	resp, err := client.Get(ctx, "/info", nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestClient_GetWithRange(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "bytes=0-1000", req.Header.Get("Range"))

		writer.WriteHeader(http.StatusPartialContent)
		writeString(t, writer, "partial content here")
	}))
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)
	ctx := context.Background()

	resp, err := client.GetWithRange(ctx, "/tasks/1/output", nil, 0, 1000)
	require.NoError(t, err)
	assert.Equal(t, http.StatusPartialContent, resp.StatusCode)
	assert.Equal(t, "partial content here", string(resp.Body))
}

func TestClient_QueryParams(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "val1", req.URL.Query().Get("key"))

		writer.WriteHeader(http.StatusOK)
		writeString(t, writer, `{"results":[]}`)
	}))
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)
	ctx := context.Background()

	params := url.Values{"key": {"val1"}}
	resp, err := client.Get(ctx, "/test", params)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestClient_EscapedPathSegment(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/deployments/a%2Fb%20c", req.URL.EscapedPath())
		assert.Equal(t, "/deployments/a/b c", req.URL.Path)

		writer.WriteHeader(http.StatusOK)
		writeString(t, writer, `{}`)
	}))
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)
	ctx := context.Background()

	resp, err := client.Get(ctx, "/deployments/a%2Fb%20c", nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestClient_PlainPathUnchanged(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/deployments/plain", req.URL.EscapedPath())
		assert.Equal(t, "/deployments/plain", req.URL.Path)

		writer.WriteHeader(http.StatusOK)
		writeString(t, writer, `{}`)
	}))
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)
	ctx := context.Background()

	resp, err := client.Get(ctx, "/deployments/plain", nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestClient_EscapedPathWithQuery(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/deployments/a%2Fb%20c", req.URL.EscapedPath())
		assert.Equal(t, "key=val1", req.URL.RawQuery)

		writer.WriteHeader(http.StatusOK)
		writeString(t, writer, `{}`)
	}))
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)
	ctx := context.Background()

	params := url.Values{"key": {"val1"}}
	resp, err := client.Get(ctx, "/deployments/a%2Fb%20c", params)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestAPIErrorCarriesStatusMethodAndPath(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusConflict)
		writeString(t, writer, `{"code":40000,"description":"jobs are locked"}`)
	}))
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)

	_, err := client.PutYAML(context.Background(), "/deployments/x/jobs/*", "", nil)
	require.Error(t, err)

	var apiErr *boshapi.APIError
	require.True(t, errors.As(err, &apiErr))
	assert.Equal(t, http.StatusConflict, apiErr.StatusCode)
	assert.Equal(t, http.MethodPut, apiErr.Method)
	assert.Equal(t, "/deployments/x/jobs/*", apiErr.Path)
	assert.Equal(t, 40000, apiErr.Code)
	assert.Equal(t, "jobs are locked", apiErr.Description)
	assert.Equal(t,
		"BOSH director answered PUT /deployments/x/jobs/* with HTTP 409 (code 40000): jobs are locked",
		apiErr.Error())
}

func TestAPIErrorTruncatesAHugeNonJSONBody(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusBadGateway)
		writeString(t, writer, "  "+strings.Repeat("x", 5000)+"  ")
	}))
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)

	_, err := client.Get(context.Background(), "/info", nil)

	var apiErr *boshapi.APIError
	require.True(t, errors.As(err, &apiErr))
	assert.Equal(t, 0, apiErr.Code)
	assert.Equal(t, strings.Repeat("x", 1024)+"…(truncated)", apiErr.Description)
	assert.Contains(t, err.Error(), "…(truncated)")
}

func TestAPIErrorKeepsABodyThatFitsWithoutAMarker(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusBadGateway)
		writeString(t, writer, strings.Repeat("x", 1024))
	}))
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)

	_, err := client.Get(context.Background(), "/info", nil)

	var apiErr *boshapi.APIError
	require.True(t, errors.As(err, &apiErr))
	assert.Equal(t, strings.Repeat("x", 1024), apiErr.Description)
}

func TestLastAnswerOfATransportErrorMarksATruncatedBody(t *testing.T) {
	t.Parallel()

	server, _ := countingServer(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusServiceUnavailable)
		writeString(t, writer, strings.Repeat("y", 5000))
	})

	director := boshhttp.NewClient(server.URL, nil,
		boshhttp.WithRetryConfig(retriesForTests, 5*time.Second, 10*time.Second))

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	_, err := director.Get(ctx, "/info", nil)

	var transportErr *boshapi.TransportError

	require.ErrorAs(t, err, &transportErr)
	require.NotNil(t, transportErr.LastAnswer)
	assert.Equal(t, strings.Repeat("y", 1024)+"…(truncated)", transportErr.LastAnswer.Description)
}

func TestExhaustedRetriesStillReturnAPIError(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		writer.WriteHeader(http.StatusServiceUnavailable)
		writeString(t, writer, "overloaded")
	}))
	defer server.Close()

	const retryMax = 2

	client := boshhttp.NewClient(server.URL, nil,
		boshhttp.WithRetryConfig(retryMax, time.Millisecond, time.Millisecond))

	_, err := client.Get(context.Background(), "/info", nil)
	require.Error(t, err)

	var apiErr *boshapi.APIError
	require.True(t, errors.As(err, &apiErr), "got %v", err)
	assert.Equal(t, http.StatusServiceUnavailable, apiErr.StatusCode)
	assert.Equal(t, "overloaded", apiErr.Description)
	assert.EqualValues(t, retryMax+1, hits.Load())
}

// longJSONErrorBody is the director's diff failure shape, with text of the
// given length in the error field.
func longJSONErrorBody(size int) string {
	return `{"diff":[],"error":"` + strings.Repeat("x", size) + `"}`
}

// errorDescriptionFor answers path with a 400 whose body is body, sends req
// with that path, and returns the description of the APIError.
func errorDescriptionFor(t *testing.T, req *boshhttp.Request, body string) string {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusBadRequest)
		writeString(t, writer, body)
	}))
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)

	_, err := client.Do(context.Background(), req)
	require.Error(t, err)

	var apiErr *boshapi.APIError
	require.ErrorAs(t, err, &apiErr)

	return apiErr.Description
}

func TestClient_Error_JSONBodyCutAtOneKiBOnOrdinaryRoute(t *testing.T) {
	t.Parallel()

	for _, path := range []string{"/releases/diff", "/deployments/x", "/diff"} {
		desc := errorDescriptionFor(t,
			&boshhttp.Request{Method: http.MethodGet, Path: path}, longJSONErrorBody(5000))

		assert.Len(t, desc, 1024+len("…(truncated)"), path)
		assert.True(t, strings.HasSuffix(desc, "…(truncated)"), path)
	}
}

func TestClient_Error_DiffCallKeepsJSONBodyUpToLimit(t *testing.T) {
	t.Parallel()

	const limit = 64 * 1024

	overhead := len(longJSONErrorBody(0))

	whole := longJSONErrorBody(limit - overhead)
	require.Len(t, whole, limit)

	desc := errorDescriptionFor(t,
		&boshhttp.Request{Method: http.MethodPost, Path: "/releases/diff", KeepsDiffError: true}, whole)
	assert.Equal(t, whole, desc)

	desc = errorDescriptionFor(t,
		&boshhttp.Request{Method: http.MethodPost, Path: "/releases/diff", KeepsDiffError: true},
		longJSONErrorBody(limit-overhead+1))
	assert.Len(t, desc, limit+len("…(truncated)"))
	assert.True(t, strings.HasSuffix(desc, "…(truncated)"))
}
