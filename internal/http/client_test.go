package http_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	boshhttp "github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type staticToken struct {
	token string
}

func (s *staticToken) GetToken(ctx context.Context) (string, error) {
	return s.token, nil
}

func (s *staticToken) RefreshToken(ctx context.Context) error {
	return nil
}

func (s *staticToken) SetToken(token string, expiresAt time.Time) {
	s.token = token
}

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
	mux.HandleFunc("/tasks/42", func(writer http.ResponseWriter, req *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, map[string]interface{}{"id": 42, "state": "queued"})
	})

	server := httptest.NewServer(mux)
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)
	ctx := context.Background()

	resp, err := client.PostYAML(ctx, "/deployments", "name: cf", nil)
	require.NoError(t, err)

	var result map[string]interface{}
	err = json.Unmarshal(resp.Body, &result)
	require.NoError(t, err)
	assert.InDelta(t, float64(42), result["id"], 0)
	assert.Equal(t, "queued", result["state"])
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

	tm := &staticToken{token: "test-bearer-token"}
	client := boshhttp.NewClient(server.URL, tm)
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

	client := boshhttp.NewClient(server.URL, nil, boshhttp.WithBasicAuth("user", "pass"))
	ctx := context.Background()

	resp, err := client.Get(ctx, "/info", nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestClient_ContextID_Header(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "ctx-123", req.Header.Get("X-Bosh-Context-Id"))

		writer.WriteHeader(http.StatusOK)
		writeString(t, writer, `{}`)
	}))
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil, boshhttp.WithContextID("ctx-123"))
	ctx := context.Background()

	resp, err := client.Get(ctx, "/deployments", nil)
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
