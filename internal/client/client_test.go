package client_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	. "github.com/fivetwenty-io/boshapi/internal/client"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew_Success(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})
	defer cleanup()

	assert.NotNil(t, client)
}

func TestNew_MissingDirectorURL(t *testing.T) {
	t.Parallel()

	client, err := New(context.Background(), &boshapi.Config{
		DirectorURL: "",
		AccessToken: "test-token",
	})

	assert.Nil(t, client)
	assert.Error(t, err)
}

func TestGetInfo_Success(t *testing.T) {
	t.Parallel()

	infoResponse := map[string]interface{}{
		testFieldName:    "bosh-lite",
		"uuid":           "abc-123",
		testFieldVersion: "280.1.0",
		"cpi":            "warden_cpi",
		"user_authentication": map[string]interface{}{
			"type": "uaa",
			"options": map[string]interface{}{
				"url": "https://uaa.example.com",
			},
		},
		"features": map[string]interface{}{
			"local_dns":     map[string]interface{}{"status": true, "extras": map[string]interface{}{"domain_name": "bosh"}},
			"power_dns":     map[string]interface{}{"status": false, "extras": map[string]interface{}{"domain_name": "bosh"}},
			"snapshots":     map[string]interface{}{"status": false},
			"config_server": map[string]interface{}{"status": true, "extras": map[string]interface{}{"urls": []string{"https://10.0.0.6:8844"}}},
		},
	}

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/info" {
			writer.Header().Set("Content-Type", "application/json")
			writeJSON(t, writer, infoResponse)

			return
		}
		http.NotFound(writer, req)
	})
	defer cleanup()

	info, err := client.GetInfo(context.Background())
	require.NoError(t, err)

	assert.Equal(t, "bosh-lite", info.Name)
	assert.Equal(t, "abc-123", info.UUID)
	assert.Equal(t, "280.1.0", info.Version)
	assert.Equal(t, "warden_cpi", info.CPI)
	assert.Equal(t, "uaa", info.UserAuthentication.Type)
	assert.Equal(t, "https://uaa.example.com", info.UserAuthentication.Options.URL)

	assert.True(t, info.Features.Enabled("local_dns"))
	assert.True(t, info.Features.Enabled("config_server"))
	assert.False(t, info.Features.Enabled("power_dns"))
	assert.False(t, info.Features.Enabled("snapshots"))
	assert.False(t, info.Features.Enabled("missing"))
	assert.Equal(t, []any{"https://10.0.0.6:8844"}, info.Features["config_server"].Extras["urls"])
}

func TestGetCertificateExpiry_Success(t *testing.T) {
	t.Parallel()

	certsResponse := []map[string]interface{}{
		{
			"certificate_path": "/certs/ca",
			"expiry":           "2027-01-01T00:00:00Z",
			"days_left":        365,
		},
	}

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/director/certificate_expiry" {
			writer.Header().Set("Content-Type", "application/json")
			writeJSON(t, writer, certsResponse)

			return
		}
		http.NotFound(writer, req)
	})
	defer cleanup()

	certs, err := client.GetCertificateExpiry(context.Background())
	require.NoError(t, err)

	require.Len(t, certs, 1)
	assert.Equal(t, "/certs/ca", certs[0].Path)
	assert.Equal(t, "2027-01-01T00:00:00Z", certs[0].Expiry)
	assert.Equal(t, 365, certs[0].DaysLeft)
}

func TestResourceClientAccessors(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		writer.WriteHeader(http.StatusOK)
	})
	defer cleanup()

	assert.NotNil(t, client.Deployments(), "Deployments() should not be nil")
	assert.NotNil(t, client.Instances(), "Instances() should not be nil")
	assert.NotNil(t, client.VMs(), "VMs() should not be nil")
	assert.NotNil(t, client.Releases(), "Releases() should not be nil")
	assert.NotNil(t, client.Stemcells(), "Stemcells() should not be nil")
	assert.NotNil(t, client.StemcellUploads(), "StemcellUploads() should not be nil")
	assert.NotNil(t, client.Tasks(), "Tasks() should not be nil")
	assert.NotNil(t, client.Events(), "Events() should not be nil")
	assert.NotNil(t, client.Configs(), "Configs() should not be nil")
	assert.NotNil(t, client.CloudConfigs(), "CloudConfigs() should not be nil")
	assert.NotNil(t, client.RuntimeConfigs(), "RuntimeConfigs() should not be nil")
	assert.NotNil(t, client.CPIConfigs(), "CPIConfigs() should not be nil")
	assert.NotNil(t, client.Errands(), "Errands() should not be nil")
	assert.NotNil(t, client.CloudCheck(), "CloudCheck() should not be nil")
	assert.NotNil(t, client.Disks(), "Disks() should not be nil")
	assert.NotNil(t, client.Snapshots(), "Snapshots() should not be nil")
	assert.NotNil(t, client.Links(), "Links() should not be nil")
	assert.NotNil(t, client.LinkProviders(), "LinkProviders() should not be nil")
	assert.NotNil(t, client.LinkConsumers(), "LinkConsumers() should not be nil")
	assert.NotNil(t, client.Locks(), "Locks() should not be nil")
	assert.NotNil(t, client.Networks(), "Networks() should not be nil")
	assert.NotNil(t, client.OrphanedVMs(), "OrphanedVMs() should not be nil")
	assert.NotNil(t, client.Resurrection(), "Resurrection() should not be nil")
	assert.NotNil(t, client.Cleanup(), "Cleanup() should not be nil")
	assert.NotNil(t, client.Packages(), "Packages() should not be nil")
	assert.NotNil(t, client.SSHClient(), "SSHClient() should not be nil")
	assert.NotNil(t, client.Variables(), "Variables() should not be nil")
	assert.NotNil(t, client.DeployedVariables(), "DeployedVariables() should not be nil")
	assert.NotNil(t, client.DeploymentConfigs(), "DeploymentConfigs() should not be nil")
}

// countingUnavailable answers 503 to every request and counts the hits.
func countingUnavailable(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()

	var hits atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		writer.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)

	return server, &hits
}

func TestRetryMaxZeroSendsOneAttempt(t *testing.T) {
	t.Parallel()

	server, hits := countingUnavailable(t)

	client, err := New(context.Background(), &boshapi.Config{
		DirectorURL: server.URL,
		AccessToken: "test-token",
		RetryMax:    0,
	})
	require.NoError(t, err)

	_, err = client.GetInfo(context.Background())
	require.Error(t, err)
	assert.EqualValues(t, 1, hits.Load())
}

func TestRetryMaxFromConfigBoundsTheAttempts(t *testing.T) {
	t.Parallel()

	server, hits := countingUnavailable(t)

	client, err := New(context.Background(), &boshapi.Config{
		DirectorURL:  server.URL,
		AccessToken:  "test-token",
		RetryMax:     2,
		RetryWaitMin: time.Millisecond,
		RetryWaitMax: time.Millisecond,
	})
	require.NoError(t, err)

	_, err = client.GetInfo(context.Background())
	require.Error(t, err)
	assert.EqualValues(t, 3, hits.Load())
}
