package client_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	. "github.com/fivetwenty-io/boshapi/v1/internal/client"
	"github.com/fivetwenty-io/boshapi/v1/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew_Success(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	defer cleanup()

	assert.NotNil(t, c)
}

func TestNew_MissingDirectorURL(t *testing.T) {
	t.Parallel()

	c, err := New(context.Background(), &boshapi.Config{
		DirectorURL: "",
		AccessToken: "test-token",
	})

	assert.Nil(t, c)
	assert.Error(t, err)
}

func TestGetInfo_Success(t *testing.T) {
	t.Parallel()

	infoResponse := map[string]interface{}{
		"name":    "bosh-lite",
		"uuid":    "abc-123",
		"version": "280.1.0",
		"cpi":     "warden_cpi",
		"user_authentication": map[string]interface{}{
			"type": "uaa",
			"options": map[string]interface{}{
				"url": "https://uaa.example.com",
			},
		},
	}

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/info" {
			w.Header().Set("Content-Type", "application/json")
			err := json.NewEncoder(w).Encode(infoResponse)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
			}
			return
		}
		http.NotFound(w, r)
	})
	defer cleanup()

	info, err := c.GetInfo(context.Background())
	require.NoError(t, err)

	assert.Equal(t, "bosh-lite", info.Name)
	assert.Equal(t, "abc-123", info.UUID)
	assert.Equal(t, "280.1.0", info.Version)
	assert.Equal(t, "warden_cpi", info.CPI)
	assert.Equal(t, "uaa", info.UserAuthentication.Type)
	assert.Equal(t, "https://uaa.example.com", info.UserAuthentication.Options.URL)
}

func TestGetCertificateExpiry_Success(t *testing.T) {
	t.Parallel()

	certsResponse := []map[string]interface{}{
		{
			"path":      "/certs/ca",
			"expiry":    "2027-01-01",
			"days_left": 365,
		},
	}

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/director/certificate_expiry" {
			w.Header().Set("Content-Type", "application/json")
			err := json.NewEncoder(w).Encode(certsResponse)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
			}
			return
		}
		http.NotFound(w, r)
	})
	defer cleanup()

	certs, err := c.GetCertificateExpiry(context.Background())
	require.NoError(t, err)

	require.Len(t, certs, 1)
	assert.Equal(t, "/certs/ca", certs[0].Path)
	assert.Equal(t, "2027-01-01", certs[0].Expiry)
	assert.Equal(t, 365, certs[0].DaysLeft)
}

func TestResourceClientAccessors(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	defer cleanup()

	assert.NotNil(t, c.Deployments(), "Deployments() should not be nil")
	assert.NotNil(t, c.Instances(), "Instances() should not be nil")
	assert.NotNil(t, c.VMs(), "VMs() should not be nil")
	assert.NotNil(t, c.Releases(), "Releases() should not be nil")
	assert.NotNil(t, c.Stemcells(), "Stemcells() should not be nil")
	assert.NotNil(t, c.StemcellUploads(), "StemcellUploads() should not be nil")
	assert.NotNil(t, c.Tasks(), "Tasks() should not be nil")
	assert.NotNil(t, c.Events(), "Events() should not be nil")
	assert.NotNil(t, c.Configs(), "Configs() should not be nil")
	assert.NotNil(t, c.CloudConfigs(), "CloudConfigs() should not be nil")
	assert.NotNil(t, c.RuntimeConfigs(), "RuntimeConfigs() should not be nil")
	assert.NotNil(t, c.CPIConfigs(), "CPIConfigs() should not be nil")
	assert.NotNil(t, c.Errands(), "Errands() should not be nil")
	assert.NotNil(t, c.CloudCheck(), "CloudCheck() should not be nil")
	assert.NotNil(t, c.Disks(), "Disks() should not be nil")
	assert.NotNil(t, c.Snapshots(), "Snapshots() should not be nil")
	assert.NotNil(t, c.Links(), "Links() should not be nil")
	assert.NotNil(t, c.LinkProviders(), "LinkProviders() should not be nil")
	assert.NotNil(t, c.LinkConsumers(), "LinkConsumers() should not be nil")
	assert.NotNil(t, c.Locks(), "Locks() should not be nil")
	assert.NotNil(t, c.Networks(), "Networks() should not be nil")
	assert.NotNil(t, c.OrphanedVMs(), "OrphanedVMs() should not be nil")
	assert.NotNil(t, c.Resurrection(), "Resurrection() should not be nil")
	assert.NotNil(t, c.Cleanup(), "Cleanup() should not be nil")
	assert.NotNil(t, c.Packages(), "Packages() should not be nil")
	assert.NotNil(t, c.SSHClient(), "SSHClient() should not be nil")
	assert.NotNil(t, c.Variables(), "Variables() should not be nil")
	assert.NotNil(t, c.DeployedVariables(), "DeployedVariables() should not be nil")
	assert.NotNil(t, c.DeploymentConfigs(), "DeploymentConfigs() should not be nil")
}
