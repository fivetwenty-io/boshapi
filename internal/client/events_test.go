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

func TestEventsClient_List(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/events", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]boshapi.Event{
			{
				ID:         "1",
				User:       "admin",
				Action:     "create",
				ObjectType: "deployment",
				ObjectName: "cf",
				Timestamp:  1234567890,
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	events, err := c.Events().List(ctx, nil)
	require.NoError(t, err)
	require.Len(t, events, 1)

	assert.Equal(t, "1", events[0].ID)
	assert.Equal(t, "admin", events[0].User)
	assert.Equal(t, "create", events[0].Action)
	assert.Equal(t, "deployment", events[0].ObjectType)
	assert.Equal(t, "cf", events[0].ObjectName)
	assert.Equal(t, int64(1234567890), events[0].Timestamp)
}

func TestEventsClient_ListWithOptions(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/events", r.URL.Path)
		assert.Equal(t, "cf", r.URL.Query().Get("deployment"))
		assert.Equal(t, "create", r.URL.Query().Get("action"))

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]boshapi.Event{
			{
				ID:         "1",
				User:       "admin",
				Action:     "create",
				ObjectType: "deployment",
				ObjectName: "cf",
				Timestamp:  1234567890,
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	events, err := c.Events().List(ctx, &boshapi.EventListOptions{
		Deployment: "cf",
		Action:     "create",
	})
	require.NoError(t, err)
	require.Len(t, events, 1)

	assert.Equal(t, "1", events[0].ID)
	assert.Equal(t, "create", events[0].Action)
}

func TestEventsClient_Get(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/events/1", r.URL.Path)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(boshapi.Event{
			ID:         "1",
			User:       "admin",
			Action:     "create",
			ObjectType: "deployment",
			ObjectName: "cf",
			Timestamp:  1234567890,
		})
	})
	defer cleanup()

	ctx := context.Background()
	event, err := c.Events().Get(ctx, "1")
	require.NoError(t, err)

	assert.Equal(t, "1", event.ID)
	assert.Equal(t, "admin", event.User)
	assert.Equal(t, "create", event.Action)
	assert.Equal(t, "deployment", event.ObjectType)
	assert.Equal(t, "cf", event.ObjectName)
	assert.Equal(t, int64(1234567890), event.Timestamp)
}

func TestEventsClient_Create(t *testing.T) {
	t.Parallel()

	c, cleanup := setupTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/events", r.URL.Path)

		var body map[string]interface{}
		err := json.NewDecoder(r.Body).Decode(&body)
		require.NoError(t, err)

		assert.Equal(t, "create", body["action"])
		assert.Equal(t, "deployment", body["object_type"])

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("{}"))
	})
	defer cleanup()

	ctx := context.Background()
	err := c.Events().Create(ctx, &boshapi.CreateEventRequest{
		Action:     "create",
		ObjectType: "deployment",
	})
	require.NoError(t, err)
}
