package http_test

import (
	"context"
	"encoding/json"
	"fmt"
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

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/test", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{"key":"value"}`)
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

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		defer r.Body.Close()

		var payload map[string]interface{}
		err = json.Unmarshal(body, &payload)
		assert.NoError(t, err, "request body should be valid JSON")

		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{}`)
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

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "text/yaml", r.Header.Get("Content-Type"))

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		defer r.Body.Close()

		assert.Equal(t, "name: cf", string(body))

		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{}`)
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

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPut, r.Method)

		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{}`)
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

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)

		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{}`)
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
	mux.HandleFunc("/deployments", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/tasks/42")
		w.WriteHeader(http.StatusFound)
	})
	mux.HandleFunc("/tasks/42", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"id": 42, "state": "queued"})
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
	assert.Equal(t, float64(42), result["id"])
	assert.Equal(t, "queued", result["state"])
}

func TestClient_ErrorParsing(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"code":20000,"description":"Director not found"}`)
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

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		assert.Equal(t, "Bearer test-bearer-token", authHeader)

		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{}`)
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

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		assert.True(t, ok, "Basic auth should be present")
		assert.Equal(t, "user", user)
		assert.Equal(t, "pass", pass)

		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{}`)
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

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "ctx-123", r.Header.Get("X-Bosh-Context-Id"))

		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{}`)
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

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "bytes=0-1000", r.Header.Get("Range"))

		w.WriteHeader(http.StatusPartialContent)
		fmt.Fprint(w, "partial content here")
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

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "val1", r.URL.Query().Get("key"))

		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{"results":[]}`)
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
		_, writeErr := fmt.Fprint(writer, `{}`)
		assert.NoError(t, writeErr)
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
		_, writeErr := fmt.Fprint(writer, `{}`)
		assert.NoError(t, writeErr)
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
		_, writeErr := fmt.Fprint(writer, `{}`)
		assert.NoError(t, writeErr)
	}))
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)
	ctx := context.Background()

	params := url.Values{"key": {"val1"}}
	resp, err := client.Get(ctx, "/deployments/a%2Fb%20c", params)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}
