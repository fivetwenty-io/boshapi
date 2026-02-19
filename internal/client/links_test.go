package client_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/fivetwenty-io/boshapi/v1/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLinksClient_List(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/links", r.URL.Path)
		assert.Equal(t, "cf", r.URL.Query().Get("deployment"))

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]boshapi.Link{
			{
				ID:             "1",
				Name:           "db",
				LinkConsumerID: "c1",
				LinkProviderID: "p1",
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	links, err := c.Links().List(ctx, "cf")
	require.NoError(t, err)
	require.Len(t, links, 1)
	assert.Equal(t, "1", links[0].ID)
	assert.Equal(t, "db", links[0].Name)
	assert.Equal(t, "c1", links[0].LinkConsumerID)
	assert.Equal(t, "p1", links[0].LinkProviderID)
}

func TestLinksClient_Create(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/links", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.Link{
			ID:             "1",
			Name:           "db",
			LinkConsumerID: "c1",
			LinkProviderID: "p1",
		})
	})
	defer cleanup()

	ctx := context.Background()
	link, err := c.Links().Create(ctx, &boshapi.CreateLinkRequest{})
	require.NoError(t, err)
	assert.Equal(t, "1", link.ID)
	assert.Equal(t, "db", link.Name)
}

func TestLinksClient_Delete(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Equal(t, "/links/1", r.URL.Path)

		w.WriteHeader(http.StatusNoContent)
	})
	defer cleanup()

	ctx := context.Background()
	err := c.Links().Delete(ctx, "1")
	require.NoError(t, err)
}

func TestLinksClient_GetAddress(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/link_address", r.URL.Path)
		assert.Equal(t, "1", r.URL.Query().Get("link_id"))

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.LinkAddress{
			Address: "q-s0.db.default.cf.bosh",
		})
	})
	defer cleanup()

	ctx := context.Background()
	addr, err := c.Links().GetAddress(ctx, &boshapi.LinkAddressOptions{LinkID: "1"})
	require.NoError(t, err)
	assert.Equal(t, "q-s0.db.default.cf.bosh", addr.Address)
}

func TestLinkProvidersClient_List(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/link_providers", r.URL.Path)
		assert.Equal(t, "cf", r.URL.Query().Get("deployment"))

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]boshapi.LinkProvider{
			{
				ID:             "1",
				Name:           "db",
				Shared:         true,
				DeploymentName: "cf",
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	providers, err := c.LinkProviders().List(ctx, "cf")
	require.NoError(t, err)
	require.Len(t, providers, 1)
	assert.Equal(t, "1", providers[0].ID)
	assert.Equal(t, "db", providers[0].Name)
	assert.True(t, providers[0].Shared)
	assert.Equal(t, "cf", providers[0].DeploymentName)
}

func TestLinkConsumersClient_List(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/link_consumers", r.URL.Path)
		assert.Equal(t, "cf", r.URL.Query().Get("deployment"))

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]boshapi.LinkConsumer{
			{
				ID:             "1",
				Name:           "db",
				DeploymentName: "cf",
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	consumers, err := c.LinkConsumers().List(ctx, "cf")
	require.NoError(t, err)
	require.Len(t, consumers, 1)
	assert.Equal(t, "1", consumers[0].ID)
	assert.Equal(t, "db", consumers[0].Name)
	assert.Equal(t, "cf", consumers[0].DeploymentName)
}
