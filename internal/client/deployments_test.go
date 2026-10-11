package client_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeploymentsClient_List(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployments", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, []map[string]interface{}{
			{
				testFieldName: "cf",
				"teams":       []string{"team1"},
				"releases": []map[string]string{
					{testFieldName: "cf", testFieldVersion: testVersion10},
				},
				"stemcells": []map[string]string{
					{testFieldName: "ubuntu", testFieldVersion: testVersion10},
				},
			},
		})
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	deployments, err := client.Deployments().List(ctx, nil)
	require.NoError(t, err)
	require.Len(t, deployments, 1)

	deployment := deployments[0]
	assert.Equal(t, "cf", deployment.Name)
	assert.Equal(t, []string{"team1"}, deployment.Teams)

	require.Len(t, deployment.Releases, 1)
	assert.Equal(t, "cf", deployment.Releases[0].Name)
	assert.Equal(t, testVersion10, deployment.Releases[0].Version)

	require.Len(t, deployment.Stemcells, 1)
	assert.Equal(t, "ubuntu", deployment.Stemcells[0].Name)
	assert.Equal(t, testVersion10, deployment.Stemcells[0].Version)
}

func TestDeploymentsClient_Get(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployments/cf", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, map[string]string{
			"manifest": testManifestCF,
		})
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	deployment, err := client.Deployments().Get(ctx, "cf")
	require.NoError(t, err)
	assert.Equal(t, testManifestCF, deployment.Manifest)
}

func TestDeploymentsClient_Get_EscapesName(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, "/deployments/a%2Fb%20c", req.URL.EscapedPath())

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, map[string]string{
			"manifest": testManifestCF,
		})
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	deployment, err := client.Deployments().Get(ctx, "a/b c")
	require.NoError(t, err)
	assert.Equal(t, testManifestCF, deployment.Manifest)
}

func TestDeploymentsClient_Deploy(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments", req.URL.Path)
		assert.Equal(t, "text/yaml", req.Header.Get("Content-Type"))

		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)
		assert.NotEmpty(t, body)

		writeTaskRedirect(writer, 42)
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	manifest := testManifestCF
	task, err := client.Deployments().Deploy(ctx, manifest, nil)
	require.NoError(t, err)
	assert.Equal(t, 42, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestDeploymentsClient_DeployWithOptions(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments", req.URL.Path)
		assert.Equal(t, "text/yaml", req.Header.Get("Content-Type"))

		query := req.URL.Query()
		assert.Equal(t, "true", query.Get("recreate"))
		assert.Equal(t, "true", query.Get("recreate_persistent_disks"))
		assert.Equal(t, "true", query.Get("fix"))
		assert.Equal(t, "true", query.Get("dry_run"))
		assert.Equal(t, "*", query.Get("skip_drain"))
		assert.Equal(t, "2", query.Get("canaries"))
		assert.Equal(t, "5", query.Get("max_in_flight"))
		assert.Equal(t, testTimestamp, query.Get("recreate_vms_created_before"))
		assert.Equal(t, "true", query.Get("force_latest_variables"))

		writeTaskRedirect(writer, 45)
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	task, err := client.Deployments().Deploy(ctx, testManifestCF, &boshapi.DeployOptions{
		Recreate:                 true,
		RecreatePersistent:       true,
		Fix:                      true,
		DryRun:                   true,
		SkipDrain:                "*",
		Canaries:                 "2",
		MaxInFlight:              "5",
		RecreateVMsCreatedBefore: testTimestamp,
		ForceLatestVariables:     true,
	})
	require.NoError(t, err)
	assert.Equal(t, 45, task.ID)
}

func TestDeploymentsClient_DeployRecreateVMsCreatedBeforeRequiresRecreate(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		t.Error("no request should be sent when client-side validation fails")
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	_, err := client.Deployments().Deploy(ctx, testManifestCF, &boshapi.DeployOptions{
		RecreateVMsCreatedBefore: testTimestamp,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, boshapi.ErrRecreateVMsCreatedBeforeRequiresRecreate)
}

func TestDeploymentsClient_DeployInvalidRecreateVMsCreatedBefore(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		t.Error("no request should be sent when client-side validation fails")
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	_, err := client.Deployments().Deploy(ctx, testManifestCF, &boshapi.DeployOptions{
		Recreate:                 true,
		RecreateVMsCreatedBefore: "not-a-timestamp",
	})
	require.Error(t, err)
	assert.ErrorContains(t, err, "RFC 3339")
}

func TestDeploymentsClient_Delete(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)
		assert.Equal(t, "/deployments/cf", req.URL.Path)

		writeTaskRedirect(writer, 43)
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	task, err := client.Deployments().Delete(ctx, "cf", nil)
	require.NoError(t, err)
	assert.Equal(t, 43, task.ID)
	assert.Equal(t, taskStateQueued, task.State)
}

func TestDeploymentsClient_DeleteWithForce(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)
		assert.Equal(t, "/deployments/cf", req.URL.Path)
		assert.Equal(t, "true", req.URL.Query().Get("force"))

		writeTaskRedirect(writer, 44)
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	task, err := client.Deployments().Delete(ctx, "cf", &boshapi.DeleteDeploymentOptions{Force: true})
	require.NoError(t, err)
	assert.Equal(t, 44, task.ID)
}

// diffDirector mimics the director's diff route, which is declared with
// consumes: :yaml and so answers 404 unless the media type is text/yaml.
func diffDirector(t *testing.T, gotBody *string, gotQuery *url.Values) http.HandlerFunc {
	t.Helper()

	return func(writer http.ResponseWriter, req *http.Request) {
		mediaType := strings.Split(req.Header.Get("Content-Type"), ";")[0]
		if req.Method != http.MethodPost || req.URL.Path != "/deployments/cf/diff" || mediaType != "text/yaml" {
			http.NotFound(writer, req)

			return
		}

		raw, err := io.ReadAll(req.Body)
		assert.NoError(t, err)

		*gotBody = string(raw)
		*gotQuery = req.URL.Query()

		writer.Header().Set("Content-Type", "application/json")
		writeString(t, writer, `{"context":{},"diff":[["name: cf2","added"]]}`)
	}
}

func TestDeploymentsClient_DiffSendsRawYAMLManifest(t *testing.T) {
	t.Parallel()

	var gotBody string

	var gotQuery url.Values

	client, cleanup := setupTestClient(t, diffDirector(t, &gotBody, &gotQuery))
	defer cleanup()

	diff, err := client.Deployments().Diff(context.Background(), "cf", "---\nname: cf2", nil)
	require.NoError(t, err)
	require.Len(t, diff.Diff, 1)
	assert.Equal(t, "---\nname: cf2", gotBody)
	assert.NotContains(t, gotQuery, "redact")
}

func TestDeploymentsClient_DiffNoRedactIsAQueryParameter(t *testing.T) {
	t.Parallel()

	var gotBody string

	var gotQuery url.Values

	client, cleanup := setupTestClient(t, diffDirector(t, &gotBody, &gotQuery))
	defer cleanup()

	_, err := client.Deployments().Diff(context.Background(), "cf", "name: cf", &boshapi.DiffOptions{NoRedact: true})
	require.NoError(t, err)
	assert.Equal(t, "name: cf", gotBody)
	assert.Equal(t, "false", gotQuery.Get("redact"))
}

// TestDeploymentsClient_DiffRedactsByDefault pins that the zero value of the
// options, which a caller gets from &DiffOptions{}, leaves redaction on,
// because an unredacted diff can carry secrets into logs.
func TestDeploymentsClient_DiffRedactsByDefault(t *testing.T) {
	t.Parallel()

	var gotBody string

	var gotQuery url.Values

	client, cleanup := setupTestClient(t, diffDirector(t, &gotBody, &gotQuery))
	defer cleanup()

	_, err := client.Deployments().Diff(context.Background(), "cf", "name: cf", &boshapi.DiffOptions{})
	require.NoError(t, err)
	assert.NotContains(t, gotQuery, "redact")
}

func TestDeploymentsClient_DiffReturnsTheDirectorsError(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writeString(t, writer, `{"diff":[],"error":"Unable to diff manifest: bad yaml"}`)
	})
	defer cleanup()

	diff, err := client.Deployments().Diff(context.Background(), "cf", "name: cf", nil)
	require.Error(t, err)
	assert.Nil(t, diff)
	assert.Contains(t, err.Error(), "Unable to diff manifest: bad yaml")
	assert.Contains(t, err.Error(), "cf")
}

func TestDeploymentsClient_DiffErrorIsTypedAndKeepsTheBacktraceOutOfItsText(t *testing.T) {
	t.Parallel()

	const message = "Unable to diff manifest: #<Psych::SyntaxError: bad yaml>\n/var/vcap/packages/director/lib/x.rb:12:in `parse'\n/var/vcap/y.rb:3"

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(map[string]any{"diff": []any{}, "error": message})
	})
	defer cleanup()

	diff, err := client.Deployments().Diff(context.Background(), "cf", "name: cf", nil)
	assert.Nil(t, diff)

	var diffErr *boshapi.DiffError
	require.ErrorAs(t, err, &diffErr)
	assert.Equal(t, message, diffErr.Message)
	assert.Equal(t, "deployment cf", diffErr.Target)
	assert.NotContains(t, err.Error(), "\n")
	assert.NotContains(t, err.Error(), "x.rb")
	assert.Contains(t, err.Error(), "Unable to diff manifest: #<Psych::SyntaxError: bad yaml>")
}

func TestDeploymentsClient_Diff(t *testing.T) {
	t.Parallel()

	handler := http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/deployments/cf/diff", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeJSON(t, writer, map[string]interface{}{
			"diff": [][]string{
				{"name: cf", "name: cf2"},
			},
		})
	})

	client, cleanup := setupTestClient(t, handler)
	defer cleanup()

	ctx := context.Background()
	diff, err := client.Deployments().Diff(ctx, "cf", "---\nname: cf2", nil)
	require.NoError(t, err)
	require.NotNil(t, diff)
	require.Len(t, diff.Diff, 1)
	assert.Equal(t, []interface{}{"name: cf", "name: cf2"}, diff.Diff[0])
}

func TestDeploymentsClient_CertificateExpiry(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/deployments/cf/certificate_expiry", req.URL.Path)
		assert.Empty(t, req.URL.RawQuery)

		writer.Header().Set("Content-Type", "application/json")
		writeString(t, writer, `[{"name":"/dir/cf/router_ca","id":"4","expiry_date":"2027-03-01T12:30:00Z","days_left":141},`+
			`{"name":"/dir/cf/uaa_ca","id":"9","expiry_date":"2026-10-01T00:00:00Z","days_left":-10}]`)
	})
	defer cleanup()

	certs, err := client.Deployments().CertificateExpiry(context.Background(), "cf")
	require.NoError(t, err)
	require.Len(t, certs, 2)

	assert.Equal(t, "/dir/cf/router_ca", certs[0].Name)
	assert.Equal(t, "4", certs[0].ID)
	assert.Equal(t, "2027-03-01T12:30:00Z", certs[0].ExpiryDate)
	assert.Equal(t, 141, certs[0].DaysLeft)
	assert.Equal(t, -10, certs[1].DaysLeft)
}

func TestDeploymentsClient_CertificateExpiry_Empty(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writeString(t, writer, `[]`)
	})
	defer cleanup()

	certs, err := client.Deployments().CertificateExpiry(context.Background(), "cf")
	require.NoError(t, err)
	assert.Empty(t, certs)
}

func TestDeploymentsClient_CertificateExpiry_EscapesName(t *testing.T) {
	t.Parallel()

	var gotURI string

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		gotURI = req.RequestURI

		writer.Header().Set("Content-Type", "application/json")
		writeString(t, writer, `[]`)
	})
	defer cleanup()

	_, err := client.Deployments().CertificateExpiry(context.Background(), "a/b c")
	require.NoError(t, err)

	assert.Equal(t, "/deployments/a%2Fb%20c/certificate_expiry", gotURI)
}

func TestDeploymentsClient_CertificateExpiry_DeploymentNotFound(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusNotFound)
		writeString(t, writer, `{"code":70000,"description":"Deployment 'cf' doesn't exist"}`)
	})
	defer cleanup()

	_, err := client.Deployments().CertificateExpiry(context.Background(), "cf")
	require.Error(t, err)

	var apiErr *boshapi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, boshapi.ErrorCodeDeploymentNotFound, apiErr.Code)
	assert.True(t, boshapi.IsNotFound(err))
}
