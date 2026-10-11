package client_test

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigsClient_List(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/configs", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.ConfigEntry{
			{
				ID:      "1",
				Name:    testConfigDefault,
				Type:    testConfigTypeCloud,
				Content: "yaml-content",
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	configs, err := client.Configs().List(ctx, nil)
	require.NoError(t, err)
	require.Len(t, configs, 1)

	assert.Equal(t, "1", configs[0].ID)
	assert.Equal(t, testConfigDefault, configs[0].Name)
	assert.Equal(t, testConfigTypeCloud, configs[0].Type)
	assert.Equal(t, "yaml-content", configs[0].Content)
}

func TestConfigsClient_Get(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/configs/1", req.URL.Path)
		assert.Empty(t, req.URL.RawQuery)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.ConfigEntry{
			ID:      "1",
			Name:    testConfigDefault,
			Type:    testConfigTypeCloud,
			Content: testConfigContentValue,
		})
	})
	defer cleanup()

	ctx := context.Background()
	config, err := client.Configs().Get(ctx, "1")
	require.NoError(t, err)

	assert.Equal(t, "1", config.ID)
	assert.Equal(t, testConfigDefault, config.Name)
	assert.Equal(t, testConfigTypeCloud, config.Type)
	assert.Equal(t, testConfigContentValue, config.Content)
}

func TestConfigsClient_Get_EscapesID(t *testing.T) {
	t.Parallel()

	var gotURI string

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		gotURI = req.RequestURI

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.ConfigEntry{ID: "a/b c?d"})
	})
	defer cleanup()

	config, err := client.Configs().Get(context.Background(), "a/b c?d")
	require.NoError(t, err)

	assert.Equal(t, "/configs/a%2Fb%20c%3Fd", gotURI)
	assert.Equal(t, "a/b c?d", config.ID)
}

func TestConfigsClient_Get_NotFound(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/configs/7", req.URL.Path)

		writer.WriteHeader(http.StatusNotFound)
	})
	defer cleanup()

	_, err := client.Configs().Get(context.Background(), "7")
	require.Error(t, err)

	var notFound *boshapi.ConfigNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, "7", notFound.ID)
	assert.True(t, boshapi.IsNotFound(err))
	assert.ErrorIs(t, err, boshapi.ErrNotFound)
}

func TestConfigsClient_Get_OtherErrorIsNotConfigNotFound(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusForbidden)
	})
	defer cleanup()

	_, err := client.Configs().Get(context.Background(), "7")
	require.Error(t, err)

	var notFound *boshapi.ConfigNotFoundError
	assert.NotErrorAs(t, err, &notFound)

	var apiErr *boshapi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusForbidden, apiErr.StatusCode)
}

func TestConfigsClient_Create(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/configs", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.ConfigEntry{
			ID:      "2",
			Name:    "test",
			Type:    testConfigTypeRuntime,
			Content: testConfigContentValue,
		})
	})
	defer cleanup()

	ctx := context.Background()
	config, err := client.Configs().Create(ctx, &boshapi.CreateConfigRequest{
		Name:    "test",
		Type:    testConfigTypeRuntime,
		Content: testConfigContentValue,
	})
	require.NoError(t, err)

	assert.Equal(t, "2", config.ID)
	assert.Equal(t, "test", config.Name)
	assert.Equal(t, testConfigTypeRuntime, config.Type)
	assert.Equal(t, testConfigContentValue, config.Content)
}

func TestConfigsClient_Delete(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)
		assert.Equal(t, "/configs/1", req.URL.Path)
		assert.Empty(t, req.URL.RawQuery)

		writer.WriteHeader(http.StatusNoContent)
	})
	defer cleanup()

	ctx := context.Background()
	err := client.Configs().Delete(ctx, "1")
	require.NoError(t, err)
}

func TestConfigsClient_Delete_EscapesID(t *testing.T) {
	t.Parallel()

	var gotURI string

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		gotURI = req.RequestURI

		writer.WriteHeader(http.StatusNoContent)
	})
	defer cleanup()

	err := client.Configs().Delete(context.Background(), "a/b c?d")
	require.NoError(t, err)
	assert.Equal(t, "/configs/a%2Fb%20c%3Fd", gotURI)
}

func TestConfigsClient_Delete_NotFound(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/configs/7", req.URL.Path)

		writer.WriteHeader(http.StatusNotFound)
	})
	defer cleanup()

	err := client.Configs().Delete(context.Background(), "7")
	require.Error(t, err)

	var notFound *boshapi.ConfigNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, "7", notFound.ID)
	assert.True(t, boshapi.IsNotFound(err))
	assert.ErrorIs(t, err, boshapi.ErrNotFound)
}

func TestConfigsClient_Delete_OtherErrorIsNotConfigNotFound(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusForbidden)
	})
	defer cleanup()

	err := client.Configs().Delete(context.Background(), "7")
	require.Error(t, err)

	var notFound *boshapi.ConfigNotFoundError
	assert.NotErrorAs(t, err, &notFound)

	var apiErr *boshapi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusForbidden, apiErr.StatusCode)
}

func TestConfigsClient_DeleteByTypeAndName(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)
		assert.Equal(t, "/configs", req.URL.Path)
		assert.Equal(t, testConfigTypeCloud, req.URL.Query().Get("type"))
		assert.Equal(t, testConfigDefault, req.URL.Query().Get(nameQueryKey))

		writer.WriteHeader(http.StatusNoContent)
	})
	defer cleanup()

	ctx := context.Background()
	err := client.Configs().DeleteByTypeAndName(ctx, testConfigTypeCloud, testConfigDefault)
	require.NoError(t, err)
}

func TestConfigsClient_Diff(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/configs/diff", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.ConfigDiff{
			Diff: [][]interface{}{{"line1", "line2"}},
		})
	})
	defer cleanup()

	ctx := context.Background()
	diff, err := client.Configs().Diff(ctx, &boshapi.ConfigDiffRequest{
		Type:    testConfigTypeCloud,
		Name:    testConfigDefault,
		Content: testConfigContentValue,
	})
	require.NoError(t, err)
	require.Len(t, diff.Diff, 1)
}

func TestCloudConfigsClient_Get(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/cloud_configs", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.ConfigVersion{
			{
				ID:      "1",
				Type:    testConfigTypeCloud,
				Content: testConfigContentValue,
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	configs, err := client.CloudConfigs().Get(ctx, nil)
	require.NoError(t, err)
	require.Len(t, configs, 1)

	assert.Equal(t, "1", configs[0].ID)
	assert.Equal(t, testConfigTypeCloud, configs[0].Type)
	assert.Equal(t, testConfigContentValue, configs[0].Content)
}

func TestCloudConfigsClient_Update(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/cloud_configs", req.URL.Path)
		assert.Equal(t, "text/yaml", req.Header.Get("Content-Type"))

		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)
		assert.NotEmpty(t, body)

		writer.WriteHeader(http.StatusOK)
	})
	defer cleanup()

	ctx := context.Background()
	err := client.CloudConfigs().Update(ctx, "cloud-config-yaml-content", nil)
	require.NoError(t, err)
}

func TestCloudConfigsClient_Diff(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/cloud_configs/diff", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.ConfigDiff{
			Diff: [][]interface{}{{"added-line", "added"}},
		})
	})
	defer cleanup()

	ctx := context.Background()
	diff, err := client.CloudConfigs().Diff(ctx, "cloud-config-yaml-content", nil)
	require.NoError(t, err)
	require.Len(t, diff.Diff, 1)
}

func TestRuntimeConfigsClient_Get(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/runtime_configs", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.ConfigVersion{
			{
				ID:      "1",
				Type:    testConfigTypeRuntime,
				Content: testConfigContentValue,
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	configs, err := client.RuntimeConfigs().Get(ctx, nil)
	require.NoError(t, err)
	require.Len(t, configs, 1)

	assert.Equal(t, "1", configs[0].ID)
	assert.Equal(t, testConfigTypeRuntime, configs[0].Type)
}

func TestRuntimeConfigsClient_Update(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/runtime_configs", req.URL.Path)
		assert.Equal(t, "text/yaml", req.Header.Get("Content-Type"))

		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)
		assert.NotEmpty(t, body)

		writer.WriteHeader(http.StatusOK)
	})
	defer cleanup()

	ctx := context.Background()
	err := client.RuntimeConfigs().Update(ctx, "runtime-config-yaml-content", nil)
	require.NoError(t, err)
}

func TestCPIConfigsClient_Get(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/cpi_configs", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.ConfigVersion{
			{
				ID:      "1",
				Type:    "cpi",
				Content: testConfigContentValue,
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	configs, err := client.CPIConfigs().Get(ctx, nil)
	require.NoError(t, err)
	require.Len(t, configs, 1)

	assert.Equal(t, "1", configs[0].ID)
	assert.Equal(t, "cpi", configs[0].Type)
}

func TestCPIConfigsClient_Update(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/cpi_configs", req.URL.Path)
		assert.Equal(t, "text/yaml", req.Header.Get("Content-Type"))

		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)
		assert.NotEmpty(t, body)

		writer.WriteHeader(http.StatusOK)
	})
	defer cleanup()

	ctx := context.Background()
	err := client.CPIConfigs().Update(ctx, "cpi-config-yaml-content")
	require.NoError(t, err)
}

// captureConfigListQuery lists configs with opts and returns the raw query
// the client sent to the director.
func captureConfigListQuery(t *testing.T, opts *boshapi.ConfigListOptions) url.Values {
	t.Helper()

	var got url.Values

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		got = req.URL.Query()

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.ConfigEntry{})
	})
	defer cleanup()

	_, err := client.Configs().List(context.Background(), opts)
	require.NoError(t, err)

	return got
}

func TestConfigListSendsLatestFalse(t *testing.T) {
	t.Parallel()

	got := captureConfigListQuery(t, &boshapi.ConfigListOptions{Type: testConfigTypeCloud})

	assert.Equal(t, []string{"false"}, got["latest"], "latest must be sent explicitly or the director returns latest-only")
	assert.NotContains(t, got, "limit")
	assert.Equal(t, testConfigTypeCloud, got.Get("type"))
}

func TestConfigListSendsLatestFalseWithoutOptions(t *testing.T) {
	t.Parallel()

	got := captureConfigListQuery(t, nil)

	assert.Equal(t, []string{"false"}, got["latest"])
}

func TestConfigListSendsLatestTrue(t *testing.T) {
	t.Parallel()

	got := captureConfigListQuery(t, &boshapi.ConfigListOptions{Latest: true})

	assert.Equal(t, []string{"true"}, got["latest"])
}

func TestConfigListSendsLimit(t *testing.T) {
	t.Parallel()

	got := captureConfigListQuery(t, &boshapi.ConfigListOptions{Name: testConfigDefault, Limit: 5})

	assert.Equal(t, []string{"5"}, got["limit"])
	assert.Equal(t, []string{"false"}, got["latest"])
	assert.Equal(t, testConfigDefault, got.Get("name"))
}

func TestConfigListOmitsNonPositiveLimit(t *testing.T) {
	t.Parallel()

	got := captureConfigListQuery(t, &boshapi.ConfigListOptions{Limit: -3})

	assert.NotContains(t, got, "limit")
}

func TestConfigEntry_DecodesTeam(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
		want string
	}{
		{"a team", `{"id":"1","name":"default","type":"cloud","content":"x","team":"dev"}`, "dev"},
		{"a null team", `{"id":"1","name":"default","type":"cloud","content":"x","team":null}`, ""},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
				writer.Header().Set("Content-Type", "application/json")
				_, err := io.WriteString(writer, testCase.body)
				assert.NoError(t, err)
			})
			defer cleanup()

			config, err := client.Configs().Get(context.Background(), "1")
			require.NoError(t, err)
			assert.Equal(t, testCase.want, config.Team)
		})
	}
}

func TestConfigVersion_DecodesTeam(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
		want string
	}{
		{"a team", `[{"id":"1","type":"cloud","content":"x","team":"dev"}]`, "dev"},
		{"a null team", `[{"id":"1","type":"cloud","content":"x","team":null}]`, ""},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
				writer.Header().Set("Content-Type", "application/json")
				_, err := io.WriteString(writer, testCase.body)
				assert.NoError(t, err)
			})
			defer cleanup()

			configs, err := client.CloudConfigs().Get(context.Background(), nil)
			require.NoError(t, err)
			require.Len(t, configs, 1)
			assert.Equal(t, testCase.want, configs[0].Team)
		})
	}
}
