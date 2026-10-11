package client_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/fivetwenty-io/boshapi/internal/client"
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

func TestConfigsClient_RefusesAnIDThatIsNotAnInteger(t *testing.T) {
	t.Parallel()

	var requests atomic.Int32

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		requests.Add(1)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeString(t, writer, "[]")
	})
	defer cleanup()

	for _, id := range []string{"", "  ", ".", "..", "a/b", "a/b c?d", "abc", "-1", "+1", "1.5", "1 ", "\u0663"} {
		_, getErr := client.Configs().Get(context.Background(), id)
		require.ErrorIs(t, getErr, boshapi.ErrConfigIDInvalid, "get %q", id)

		deleteErr := client.Configs().Delete(context.Background(), id)
		require.ErrorIs(t, deleteErr, boshapi.ErrConfigIDInvalid, "delete %q", id)
	}

	assert.Zero(t, requests.Load(), "a bad ID must reach another route or none, so nothing may be sent")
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

func TestConfigsClient_Delete_NotFoundNamesTheVerbAndKeepsTheAPIError(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusNotFound)
		writeString(t, writer, `{"code":440012,"description":"Config 7 not found"}`)
	})
	defer cleanup()

	err := client.Configs().Delete(context.Background(), "7")
	require.Error(t, err)

	assert.Contains(t, err.Error(), "DELETE")
	assert.NotContains(t, err.Error(), "GET")

	var apiErr *boshapi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
	assert.Equal(t, 440012, apiErr.Code)
	assert.Equal(t, http.MethodDelete, apiErr.Method)
}

func TestConfigsClient_Get_NotFoundNamesTheVerbAndKeepsTheAPIError(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusNotFound)
		writeString(t, writer, `{"code":440012,"description":"Config 7 not found"}`)
	})
	defer cleanup()

	_, err := client.Configs().Get(context.Background(), "7")
	require.Error(t, err)

	assert.Contains(t, err.Error(), "GET")
	assert.NotContains(t, err.Error(), "DELETE")

	var apiErr *boshapi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, 440012, apiErr.Code)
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
		writeString(t, writer, `[{"properties":"yaml","created_at":"`+testConfigCreatedAt+`"}]`)
	})
	defer cleanup()

	ctx := context.Background()
	configs, err := client.CloudConfigs().Get(ctx, nil)
	require.NoError(t, err)
	require.Len(t, configs, 1)

	assert.Equal(t, testConfigContentValue, configs[0].Properties)
	assert.Equal(t, testConfigCreatedAt, configs[0].CreatedAt)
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
		writeString(t, writer, `[{"properties":"yaml","created_at":"`+testConfigCreatedAt+`"}]`)
	})
	defer cleanup()

	ctx := context.Background()
	configs, err := client.RuntimeConfigs().Get(ctx, nil)
	require.NoError(t, err)
	require.Len(t, configs, 1)

	assert.Equal(t, testConfigContentValue, configs[0].Properties)
	assert.Equal(t, testConfigCreatedAt, configs[0].CreatedAt)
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
		writeString(t, writer, `[{"properties":"yaml","created_at":"`+testConfigCreatedAt+`"}]`)
	})
	defer cleanup()

	ctx := context.Background()
	configs, err := client.CPIConfigs().Get(ctx, nil)
	require.NoError(t, err)
	require.Len(t, configs, 1)

	assert.Equal(t, testConfigContentValue, configs[0].Properties)
	assert.Equal(t, testConfigCreatedAt, configs[0].CreatedAt)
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

// limitedConfigDirector mimics the config list routes, which answer 400
// unless the limit query parameter is present and an integer. It records the
// query and answers with one version.
func limitedConfigDirector(t *testing.T, route string, got *url.Values) http.HandlerFunc {
	t.Helper()

	return func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, route, req.URL.Path)

		*got = req.URL.Query()

		if _, err := strconv.Atoi(req.URL.Query().Get("limit")); err != nil {
			writer.WriteHeader(http.StatusBadRequest)
			writeString(t, writer, "limit is required")

			return
		}

		writer.Header().Set("Content-Type", "application/json")
		writeString(t, writer, `[{"properties":"azs: []","created_at":"2026-01-02 15:04:05 UTC"}]`)
	}
}

func TestConfigGetsSendALimit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		route string
		get   func(*client.Client, int) error
	}{
		{"cloud", "/cloud_configs", func(c *client.Client, limit int) error {
			return getCloudConfigs(c, limit)
		}},
		{"runtime", "/runtime_configs", func(c *client.Client, limit int) error {
			return getRuntimeConfigs(c, limit)
		}},
		{"cpi", "/cpi_configs", func(c *client.Client, limit int) error {
			return getCPIConfigs(c, limit)
		}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name+" defaults to the latest one", func(t *testing.T) {
			t.Parallel()

			var got url.Values

			client, cleanup := setupTestClient(t, limitedConfigDirector(t, testCase.route, &got))
			defer cleanup()

			require.NoError(t, testCase.get(client, -1))
			assert.Equal(t, "1", got.Get("limit"))
		})

		t.Run(testCase.name+" sends a chosen limit", func(t *testing.T) {
			t.Parallel()

			var got url.Values

			client, cleanup := setupTestClient(t, limitedConfigDirector(t, testCase.route, &got))
			defer cleanup()

			require.NoError(t, testCase.get(client, 5))
			assert.Equal(t, "5", got.Get("limit"))
		})
	}
}

// getCloudConfigs lists cloud configs, passing nil options when limit is
// negative and the limit otherwise.
func getCloudConfigs(client *client.Client, limit int) error {
	var opts *boshapi.CloudConfigListOptions
	if limit >= 0 {
		opts = &boshapi.CloudConfigListOptions{Limit: limit}
	}

	_, err := client.CloudConfigs().Get(context.Background(), opts)

	return err
}

func getRuntimeConfigs(client *client.Client, limit int) error {
	var opts *boshapi.RuntimeConfigListOptions
	if limit >= 0 {
		opts = &boshapi.RuntimeConfigListOptions{Limit: limit}
	}

	_, err := client.RuntimeConfigs().Get(context.Background(), opts)

	return err
}

func getCPIConfigs(client *client.Client, limit int) error {
	var opts *boshapi.CPIConfigListOptions
	if limit >= 0 {
		opts = &boshapi.CPIConfigListOptions{Limit: limit}
	}

	_, err := client.CPIConfigs().Get(context.Background(), opts)

	return err
}

// yamlDiffDirector mimics the config diff routes, which are declared with
// consumes: :yaml and so answer 404 unless the media type is text/yaml. It
// records the raw body and the query.
func yamlDiffDirector(t *testing.T, route string, gotBody *string, gotQuery *url.Values) http.HandlerFunc {
	t.Helper()

	return func(writer http.ResponseWriter, req *http.Request) {
		mediaType := strings.Split(req.Header.Get("Content-Type"), ";")[0]
		if req.Method != http.MethodPost || req.URL.Path != route || mediaType != "text/yaml" {
			http.NotFound(writer, req)

			return
		}

		raw, err := io.ReadAll(req.Body)
		assert.NoError(t, err)

		*gotBody = string(raw)
		*gotQuery = req.URL.Query()

		writer.Header().Set("Content-Type", "application/json")
		writeString(t, writer, `{"diff":[["azs: []","added"]]}`)
	}
}

func TestConfigDiffsSendRawYAML(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		route string
		diff  func(*client.Client, string) (*boshapi.ConfigDiff, error)
	}{
		{"cloud", "/cloud_configs/diff", func(c *client.Client, yaml string) (*boshapi.ConfigDiff, error) {
			return c.CloudConfigs().Diff(context.Background(), yaml, nil)
		}},
		{"runtime", "/runtime_configs/diff", func(c *client.Client, yaml string) (*boshapi.ConfigDiff, error) {
			return c.RuntimeConfigs().Diff(context.Background(), yaml, nil)
		}},
		{"cpi", "/cpi_configs/diff", func(c *client.Client, yaml string) (*boshapi.ConfigDiff, error) {
			return c.CPIConfigs().Diff(context.Background(), yaml, nil)
		}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var gotBody string

			var gotQuery url.Values

			client, cleanup := setupTestClient(t, yamlDiffDirector(t, testCase.route, &gotBody, &gotQuery))
			defer cleanup()

			diff, err := testCase.diff(client, "---\nazs: []")
			require.NoError(t, err)
			require.Len(t, diff.Diff, 1)
			assert.Equal(t, "---\nazs: []", gotBody)
			assert.NotContains(t, gotQuery, "redact")
		})
	}
}

// TestConfigDiffRedactIsAQueryParameter checks that the runtime and CPI
// diffs send redact=false in the query when redaction is off, since the
// director redacts unless that parameter is the string false, and that the
// cloud diff never sends it, since the director has no redact option there.
func TestConfigDiffRedactIsAQueryParameter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		route      string
		sendsFalse bool
		diff       func(*client.Client, *boshapi.DiffOptions) error
	}{
		{"runtime", "/runtime_configs/diff", true, func(c *client.Client, opts *boshapi.DiffOptions) error {
			_, err := c.RuntimeConfigs().Diff(context.Background(), "name: x", opts)

			return err
		}},
		{"cpi", "/cpi_configs/diff", true, func(c *client.Client, opts *boshapi.DiffOptions) error {
			_, err := c.CPIConfigs().Diff(context.Background(), "name: x", opts)

			return err
		}},
		{"cloud", "/cloud_configs/diff", false, func(c *client.Client, opts *boshapi.DiffOptions) error {
			_, err := c.CloudConfigs().Diff(context.Background(), "name: x", opts)

			return err
		}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var gotBody string

			var gotQuery url.Values

			client, cleanup := setupTestClient(t, yamlDiffDirector(t, testCase.route, &gotBody, &gotQuery))
			defer cleanup()

			require.NoError(t, testCase.diff(client, &boshapi.DiffOptions{NoRedact: true}))

			if testCase.sendsFalse {
				assert.Equal(t, "false", gotQuery.Get("redact"))
			} else {
				assert.NotContains(t, gotQuery, "redact")
			}

			require.NoError(t, testCase.diff(client, &boshapi.DiffOptions{}))
			assert.NotContains(t, gotQuery, "redact", "the zero value of the options must leave redaction on")

			require.NoError(t, testCase.diff(client, nil))
			assert.NotContains(t, gotQuery, "redact")
		})
	}
}

// TestConfigDiffNameIsAQueryParameter checks that the cloud and runtime
// diffs send the config name in the query, which is how the director picks
// the config to compare against, and that the CPI diff never sends it, since
// the director reads no name there.
func TestConfigDiffNameIsAQueryParameter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		route    string
		sendName bool
		diff     func(*client.Client, *boshapi.DiffOptions) error
	}{
		{"cloud", "/cloud_configs/diff", true, func(c *client.Client, opts *boshapi.DiffOptions) error {
			_, err := c.CloudConfigs().Diff(context.Background(), "name: x", opts)

			return err
		}},
		{"runtime", "/runtime_configs/diff", true, func(c *client.Client, opts *boshapi.DiffOptions) error {
			_, err := c.RuntimeConfigs().Diff(context.Background(), "name: x", opts)

			return err
		}},
		{"cpi", "/cpi_configs/diff", false, func(c *client.Client, opts *boshapi.DiffOptions) error {
			_, err := c.CPIConfigs().Diff(context.Background(), "name: x", opts)

			return err
		}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var gotBody string

			var gotQuery url.Values

			client, cleanup := setupTestClient(t, yamlDiffDirector(t, testCase.route, &gotBody, &gotQuery))
			defer cleanup()

			require.NoError(t, testCase.diff(client, &boshapi.DiffOptions{Name: "ops", NoRedact: true}))

			if testCase.sendName {
				assert.Equal(t, "ops", gotQuery.Get("name"))
			} else {
				assert.NotContains(t, gotQuery, "name")
			}

			require.NoError(t, testCase.diff(client, &boshapi.DiffOptions{}))
			assert.NotContains(t, gotQuery, "name")

			require.NoError(t, testCase.diff(client, nil))
			assert.NotContains(t, gotQuery, "name")
		})
	}
}

// TestConfigDiffsReturnTheErrorTheDirectorReports checks that a diff the
// director could not compute, which it answers with a 200 whose body holds an
// empty diff and an error message, comes back as an error and not as an empty
// diff.
func TestConfigDiffsReturnTheErrorTheDirectorReports(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		route string
		diff  func(*client.Client) (*boshapi.ConfigDiff, error)
	}{
		{"cloud", "/cloud_configs/diff", func(c *client.Client) (*boshapi.ConfigDiff, error) {
			return c.CloudConfigs().Diff(context.Background(), "name: x", nil)
		}},
		{"runtime", "/runtime_configs/diff", func(c *client.Client) (*boshapi.ConfigDiff, error) {
			return c.RuntimeConfigs().Diff(context.Background(), "name: x", nil)
		}},
		{"cpi", "/cpi_configs/diff", func(c *client.Client) (*boshapi.ConfigDiff, error) {
			return c.CPIConfigs().Diff(context.Background(), "name: x", nil)
		}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
				assert.Equal(t, testCase.route, req.URL.Path)

				writer.Header().Set("Content-Type", "application/json")
				writeString(t, writer, `{"diff":[],"error":"Unable to diff config: boom"}`)
			})
			defer cleanup()

			diff, err := testCase.diff(client)
			require.Error(t, err)
			assert.Nil(t, diff)
			assert.Contains(t, err.Error(), "Unable to diff config: boom")

			var diffErr *boshapi.DiffError
			require.ErrorAs(t, err, &diffErr)
			assert.Equal(t, "Unable to diff config: boom", diffErr.Message)
			assert.Equal(t, testCase.name+" config", strings.ToLower(diffErr.Target))
		})
	}
}

func TestIsRouteNotFound_FalseForAMissingConfig(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNotFound)
	})
	defer cleanup()

	_, getErr := client.Configs().Get(context.Background(), "7")
	deleteErr := client.Configs().Delete(context.Background(), "7")

	for name, err := range map[string]error{"get": getErr, "delete": deleteErr} {
		var notFound *boshapi.ConfigNotFoundError
		require.ErrorAs(t, err, &notFound, name)
		assert.False(t, boshapi.IsRouteNotFound(err), "%s: a missing config is not a missing route", name)
		assert.True(t, boshapi.IsNotFound(err), name)
	}
}

// The generic config diff route answers a config it cannot diff with a 400
// whose body holds an empty diff and an error message. It comes back as a
// DiffError, the same as the 200 form of the other diffs, while a 400 that
// carries the director's error code stays an APIError.
func TestConfigDiffsReturnADiffErrorForTheDirectors400(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		diff func(*client.Client) (*boshapi.ConfigDiff, error)
	}{
		{"config", func(c *client.Client) (*boshapi.ConfigDiff, error) {
			return c.Configs().Diff(context.Background(), &boshapi.ConfigDiffRequest{Type: "cloud", Name: "default", Content: "x"})
		}},
		{"cloud config", func(c *client.Client) (*boshapi.ConfigDiff, error) {
			return c.CloudConfigs().Diff(context.Background(), "name: x", nil)
		}},
		{"runtime config", func(c *client.Client) (*boshapi.ConfigDiff, error) {
			return c.RuntimeConfigs().Diff(context.Background(), "name: x", nil)
		}},
		{"CPI config", func(c *client.Client) (*boshapi.ConfigDiff, error) {
			return c.CPIConfigs().Diff(context.Background(), "name: x", nil)
		}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
				writer.Header().Set("Content-Type", "application/json")
				writer.WriteHeader(http.StatusBadRequest)
				writeString(t, writer, `{"diff":[],"error":"Unable to diff config content: boom"}`)
			})
			defer cleanup()

			diff, err := testCase.diff(client)
			assert.Nil(t, diff)

			var diffErr *boshapi.DiffError
			require.ErrorAs(t, err, &diffErr)
			assert.Equal(t, "Unable to diff config content: boom", diffErr.Message)
			assert.Equal(t, testCase.name, diffErr.Target)
			assert.Contains(t, err.Error(), "Unable to diff config content: boom")
		})
	}
}

// A DiffError from the 400 form unwraps to the APIError it came from, so a
// caller that tested a config diff for an APIError before keeps matching.
func TestConfigDiffErrorUnwrapsToTheAPIErrorOfTheDirectors400(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusBadRequest)
		writeString(t, writer, `{"diff":[],"error":"Unable to diff config content: boom"}`)
	})
	defer cleanup()

	_, err := client.Configs().Diff(context.Background(), &boshapi.ConfigDiffRequest{Type: "cloud", Name: "default", Content: "x"})

	var diffErr *boshapi.DiffError
	require.ErrorAs(t, err, &diffErr)

	var apiErr *boshapi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
}

// The director builds the message from the inspected content, so a long
// config can make it pass the 1 KiB that an APIError keeps of other bodies.
// The message still comes back whole as a DiffError, up to 64 KiB.
func TestConfigDiffErrorKeepsALongDirectorMessage(t *testing.T) {
	t.Parallel()

	long := "Unable to diff config content: " + strings.Repeat("x", 1500)

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusBadRequest)
		writeString(t, writer, `{"diff":[],"error":"`+long+`"}`)
	})
	defer cleanup()

	_, err := client.Configs().Diff(context.Background(), &boshapi.ConfigDiffRequest{Type: "cloud", Name: "default", Content: "x"})

	var diffErr *boshapi.DiffError
	require.ErrorAs(t, err, &diffErr)
	assert.Equal(t, long, diffErr.Message)
}

// An answer past the 64 KiB bound is cut, so it no longer parses and the
// caller gets the APIError with the start of the text.
func TestConfigDiffKeepsAnAPIErrorForAnAnswerPastTheBound(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusBadRequest)
		writeString(t, writer, `{"diff":[],"error":"`+strings.Repeat("x", 70*1024)+`"}`)
	})
	defer cleanup()

	_, err := client.Configs().Diff(context.Background(), &boshapi.ConfigDiffRequest{Type: "cloud", Name: "default", Content: "x"})

	var diffErr *boshapi.DiffError
	assert.False(t, errors.As(err, &diffErr))

	var apiErr *boshapi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
	assert.Contains(t, apiErr.Description, "(truncated)")
}

func TestConfigDiffCutsALongAnswerThatIsNotJSONAtOneKiB(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusBadRequest)
		writeString(t, writer, "<html>"+strings.Repeat("x", 5000)+"</html>")
	})
	defer cleanup()

	_, err := client.Configs().Diff(context.Background(), &boshapi.ConfigDiffRequest{Type: "cloud", Name: "default", Content: "x"})

	var apiErr *boshapi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Less(t, len(apiErr.Description), 1100)
}

// A 400 that carries the director's error code stays an APIError, even when
// its description happens to be a JSON object with an error field.
func TestConfigDiffKeepsAnAPIErrorForABadRequestWithADirectorCode(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusBadRequest)
		writeString(t, writer, `{"code":440010,"description":"{\"diff\":[],\"error\":\"boom\"}"}`)
	})
	defer cleanup()

	_, err := client.Configs().Diff(context.Background(), &boshapi.ConfigDiffRequest{})

	var diffErr *boshapi.DiffError
	assert.False(t, errors.As(err, &diffErr))

	var apiErr *boshapi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, 440010, apiErr.Code)
}

// A 400 whose JSON body has no error field is no failed diff, so it stays an
// APIError.
func TestConfigDiffKeepsAnAPIErrorForABadRequestWithoutAnErrorField(t *testing.T) {
	t.Parallel()

	for _, body := range []string{`{"diff":[]}`, `{"diff":[],"error":""}`} {
		client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
			writer.Header().Set("Content-Type", "application/json")
			writer.WriteHeader(http.StatusBadRequest)
			writeString(t, writer, body)
		})

		_, err := client.Configs().Diff(context.Background(), &boshapi.ConfigDiffRequest{})

		var diffErr *boshapi.DiffError
		assert.False(t, errors.As(err, &diffErr), body)

		var apiErr *boshapi.APIError
		require.ErrorAs(t, err, &apiErr, body)
		assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
		cleanup()
	}
}

func TestConfigDiffKeepsAnAPIErrorForABadRequestWithoutADiffMessage(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusBadRequest)
		writeString(t, writer, `{"code":440010,"description":"The following request formats are allowed"}`)
	})
	defer cleanup()

	_, err := client.Configs().Diff(context.Background(), &boshapi.ConfigDiffRequest{})

	var diffErr *boshapi.DiffError
	assert.False(t, errors.As(err, &diffErr))

	var apiErr *boshapi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, 440010, apiErr.Code)
}

func TestConfigDiffKeepsAnAPIErrorForAServerErrorWithAnErrorField(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusInternalServerError)
		writeString(t, writer, `{"diff":[],"error":"boom"}`)
	})
	defer cleanup()

	_, err := client.Configs().Diff(context.Background(), &boshapi.ConfigDiffRequest{})

	var diffErr *boshapi.DiffError
	assert.False(t, errors.As(err, &diffErr))

	var apiErr *boshapi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusInternalServerError, apiErr.StatusCode)
}

// Every diff call keeps the director's long 400 body, so the APIError of the
// deployment diff and the DiffError of the config diffs hold all of a message
// that passes 1 KiB.
func TestEveryDiffCallKeepsALongDirectorMessage(t *testing.T) {
	t.Parallel()

	long := "Unable to diff content: " + strings.Repeat("x", 1500)

	tests := []struct {
		name string
		diff func(*client.Client) error
	}{
		{"config", func(c *client.Client) error {
			_, err := c.Configs().Diff(context.Background(), &boshapi.ConfigDiffRequest{Type: "cloud", Name: "default", Content: "x"})

			return err
		}},
		{"cloud config", func(c *client.Client) error {
			_, err := c.CloudConfigs().Diff(context.Background(), "name: x", nil)

			return err
		}},
		{"runtime config", func(c *client.Client) error {
			_, err := c.RuntimeConfigs().Diff(context.Background(), "name: x", nil)

			return err
		}},
		{"CPI config", func(c *client.Client) error {
			_, err := c.CPIConfigs().Diff(context.Background(), "name: x", nil)

			return err
		}},
		{"deployment", func(c *client.Client) error {
			_, err := c.Deployments().Diff(context.Background(), "cf", "name: cf", nil)

			return err
		}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
				writer.Header().Set("Content-Type", "application/json")
				writer.WriteHeader(http.StatusBadRequest)
				writeString(t, writer, `{"diff":[],"error":"`+long+`"}`)
			})
			defer cleanup()

			err := testCase.diff(client)

			var apiErr *boshapi.APIError
			require.ErrorAs(t, err, &apiErr)
			assert.Contains(t, apiErr.Description, long)
		})
	}
}
