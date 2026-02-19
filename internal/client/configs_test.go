package client_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/fivetwenty-io/boshapi/v1/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigsClient_List(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/configs", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]boshapi.ConfigEntry{
			{
				ID:      "1",
				Name:    "default",
				Type:    "cloud",
				Content: "yaml-content",
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	configs, err := c.Configs().List(ctx, nil)
	require.NoError(t, err)
	require.Len(t, configs, 1)

	assert.Equal(t, "1", configs[0].ID)
	assert.Equal(t, "default", configs[0].Name)
	assert.Equal(t, "cloud", configs[0].Type)
	assert.Equal(t, "yaml-content", configs[0].Content)
}

func TestConfigsClient_Get(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/configs", r.URL.Path)
		assert.Equal(t, "1", r.URL.Query().Get("id"))

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]boshapi.ConfigEntry{
			{
				ID:      "1",
				Name:    "default",
				Type:    "cloud",
				Content: "yaml",
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	config, err := c.Configs().Get(ctx, "1")
	require.NoError(t, err)

	assert.Equal(t, "1", config.ID)
	assert.Equal(t, "default", config.Name)
	assert.Equal(t, "cloud", config.Type)
	assert.Equal(t, "yaml", config.Content)
}

func TestConfigsClient_Create(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/configs", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.ConfigEntry{
			ID:      "2",
			Name:    "test",
			Type:    "runtime",
			Content: "yaml",
		})
	})
	defer cleanup()

	ctx := context.Background()
	config, err := c.Configs().Create(ctx, &boshapi.CreateConfigRequest{
		Name:    "test",
		Type:    "runtime",
		Content: "yaml",
	})
	require.NoError(t, err)

	assert.Equal(t, "2", config.ID)
	assert.Equal(t, "test", config.Name)
	assert.Equal(t, "runtime", config.Type)
	assert.Equal(t, "yaml", config.Content)
}

func TestConfigsClient_Delete(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/configs", r.URL.Path)
		assert.Equal(t, "1", r.URL.Query().Get("id"))

		w.WriteHeader(http.StatusNoContent)
	})
	defer cleanup()

	ctx := context.Background()
	err := c.Configs().Delete(ctx, "1")
	require.NoError(t, err)
}

func TestConfigsClient_DeleteByTypeAndName(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/configs", r.URL.Path)
		assert.Equal(t, "cloud", r.URL.Query().Get("type"))
		assert.Equal(t, "default", r.URL.Query().Get("name"))

		w.WriteHeader(http.StatusNoContent)
	})
	defer cleanup()

	ctx := context.Background()
	err := c.Configs().DeleteByTypeAndName(ctx, "cloud", "default")
	require.NoError(t, err)
}

func TestConfigsClient_Diff(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/configs/diff", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.ConfigDiff{
			Diff: [][]interface{}{{"line1", "line2"}},
		})
	})
	defer cleanup()

	ctx := context.Background()
	diff, err := c.Configs().Diff(ctx, &boshapi.ConfigDiffRequest{
		Type:    "cloud",
		Name:    "default",
		Content: "yaml",
	})
	require.NoError(t, err)
	require.Len(t, diff.Diff, 1)
}

func TestCloudConfigsClient_Get(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/cloud_configs", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]boshapi.ConfigVersion{
			{
				ID:      "1",
				Type:    "cloud",
				Content: "yaml",
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	configs, err := c.CloudConfigs().Get(ctx, nil)
	require.NoError(t, err)
	require.Len(t, configs, 1)

	assert.Equal(t, "1", configs[0].ID)
	assert.Equal(t, "cloud", configs[0].Type)
	assert.Equal(t, "yaml", configs[0].Content)
}

func TestCloudConfigsClient_Update(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/cloud_configs", r.URL.Path)
		assert.Equal(t, "text/yaml", r.Header.Get("Content-Type"))

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		assert.NotEmpty(t, body)

		w.WriteHeader(http.StatusOK)
	})
	defer cleanup()

	ctx := context.Background()
	err := c.CloudConfigs().Update(ctx, "cloud-config-yaml-content", nil)
	require.NoError(t, err)
}

func TestCloudConfigsClient_Diff(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/cloud_configs/diff", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.ConfigDiff{
			Diff: [][]interface{}{{"added-line", "added"}},
		})
	})
	defer cleanup()

	ctx := context.Background()
	diff, err := c.CloudConfigs().Diff(ctx, "cloud-config-yaml-content", nil)
	require.NoError(t, err)
	require.Len(t, diff.Diff, 1)
}

func TestRuntimeConfigsClient_Get(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/runtime_configs", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]boshapi.ConfigVersion{
			{
				ID:      "1",
				Type:    "runtime",
				Content: "yaml",
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	configs, err := c.RuntimeConfigs().Get(ctx, nil)
	require.NoError(t, err)
	require.Len(t, configs, 1)

	assert.Equal(t, "1", configs[0].ID)
	assert.Equal(t, "runtime", configs[0].Type)
}

func TestRuntimeConfigsClient_Update(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/runtime_configs", r.URL.Path)
		assert.Equal(t, "text/yaml", r.Header.Get("Content-Type"))

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		assert.NotEmpty(t, body)

		w.WriteHeader(http.StatusOK)
	})
	defer cleanup()

	ctx := context.Background()
	err := c.RuntimeConfigs().Update(ctx, "runtime-config-yaml-content", nil)
	require.NoError(t, err)
}

func TestCPIConfigsClient_Get(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/cpi_configs", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]boshapi.ConfigVersion{
			{
				ID:      "1",
				Type:    "cpi",
				Content: "yaml",
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	configs, err := c.CPIConfigs().Get(ctx, nil)
	require.NoError(t, err)
	require.Len(t, configs, 1)

	assert.Equal(t, "1", configs[0].ID)
	assert.Equal(t, "cpi", configs[0].Type)
}

func TestCPIConfigsClient_Update(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/cpi_configs", r.URL.Path)
		assert.Equal(t, "text/yaml", r.Header.Get("Content-Type"))

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		assert.NotEmpty(t, body)

		w.WriteHeader(http.StatusOK)
	})
	defer cleanup()

	ctx := context.Background()
	err := c.CPIConfigs().Update(ctx, "cpi-config-yaml-content")
	require.NoError(t, err)
}
