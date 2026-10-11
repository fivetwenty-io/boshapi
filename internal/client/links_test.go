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

func TestLinksClient_List(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/links", req.URL.Path)
		assert.Equal(t, "cf", req.URL.Query().Get(deploymentQueryKey))

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.Link{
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
	links, err := client.Links().List(ctx, "cf")
	require.NoError(t, err)
	require.Len(t, links, 1)
	assert.Equal(t, "1", links[0].ID)
	assert.Equal(t, "db", links[0].Name)
	assert.Equal(t, "c1", links[0].LinkConsumerID)
	assert.Equal(t, "p1", links[0].LinkProviderID)
}

func TestLinksClient_Create(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/links", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.Link{
			ID:             "1",
			Name:           "db",
			LinkConsumerID: "c1",
			LinkProviderID: "p1",
		})
	})
	defer cleanup()

	ctx := context.Background()
	link, err := client.Links().Create(ctx, &boshapi.CreateLinkRequest{})
	require.NoError(t, err)
	assert.Equal(t, "1", link.ID)
	assert.Equal(t, "db", link.Name)
}

func TestLinksClient_CreateSendsTheExternalConsumerShape(t *testing.T) {
	t.Parallel()

	var raw []byte

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		var err error

		raw, err = io.ReadAll(req.Body)
		assert.NoError(t, err)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.Link{ID: "9"})
	})
	defer cleanup()

	_, err := client.Links().Create(context.Background(), &boshapi.CreateLinkRequest{
		LinkProviderID: "12",
		ConsumerName:   "my-app",
		Network:        "private",
	})
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"link_provider_id": "12",
		"link_consumer": {"owner_object": {"name": "my-app", "type": "external"}},
		"network": "private"
	}`, string(raw))
}

func TestLinksClient_CreateOmitsAnEmptyNetwork(t *testing.T) {
	t.Parallel()

	var raw []byte

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		var err error

		raw, err = io.ReadAll(req.Body)
		assert.NoError(t, err)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.Link{ID: "9"})
	})
	defer cleanup()

	_, err := client.Links().Create(context.Background(), &boshapi.CreateLinkRequest{
		LinkProviderID: "12",
		ConsumerName:   "my-app",
	})
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"link_provider_id": "12",
		"link_consumer": {"owner_object": {"name": "my-app", "type": "external"}}
	}`, string(raw))
}

func TestLinksClient_Delete(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodDelete, req.Method)
		assert.Equal(t, "/links/1", req.URL.Path)

		writer.WriteHeader(http.StatusNoContent)
	})
	defer cleanup()

	ctx := context.Background()
	err := client.Links().Delete(ctx, "1")
	require.NoError(t, err)
}

func TestLinksClient_GetAddress(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/link_address", req.URL.Path)
		assert.Equal(t, "1", req.URL.Query().Get("link_id"))

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.LinkAddress{
			Address: "q-s0.db.default.cf.bosh",
		})
	})
	defer cleanup()

	ctx := context.Background()
	addr, err := client.Links().GetAddress(ctx, &boshapi.LinkAddressOptions{LinkID: "1"})
	require.NoError(t, err)
	assert.Equal(t, "q-s0.db.default.cf.bosh", addr.Address)
}

func TestLinksClient_GetAddressSendsAZsAsAnArray(t *testing.T) {
	t.Parallel()

	var query url.Values

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		query = req.URL.Query()

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.LinkAddress{Address: "q-a1.db.default.cf.bosh"})
	})
	defer cleanup()

	_, err := client.Links().GetAddress(context.Background(), &boshapi.LinkAddressOptions{
		LinkID: "1",
		AZs:    []string{"z1", "z2"},
		Status: "healthy",
	})
	require.NoError(t, err)
	assert.Equal(t, url.Values{
		"link_id": {"1"},
		"azs[]":   {"z1", "z2"},
		"status":  {"healthy"},
	}, query)
}

func TestLinkProvidersClient_List(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/link_providers", req.URL.Path)
		assert.Equal(t, "cf", req.URL.Query().Get(deploymentQueryKey))

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.LinkProvider{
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
	providers, err := client.LinkProviders().List(ctx, "cf")
	require.NoError(t, err)
	require.Len(t, providers, 1)
	assert.Equal(t, "1", providers[0].ID)
	assert.Equal(t, "db", providers[0].Name)
	assert.True(t, providers[0].Shared)
	assert.Equal(t, "cf", providers[0].DeploymentName)
}

func TestLinkConsumersClient_List(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/link_consumers", req.URL.Path)
		assert.Equal(t, "cf", req.URL.Query().Get(deploymentQueryKey))

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.LinkConsumer{
			{
				ID:             "1",
				Name:           "db",
				DeploymentName: "cf",
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	consumers, err := client.LinkConsumers().List(ctx, "cf")
	require.NoError(t, err)
	require.Len(t, consumers, 1)
	assert.Equal(t, "1", consumers[0].ID)
	assert.Equal(t, "db", consumers[0].Name)
	assert.Equal(t, "cf", consumers[0].DeploymentName)
}
