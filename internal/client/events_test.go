package client_test

import (
	"context"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEventsClient_List(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/events", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.Event{
			{
				ID:         "1",
				User:       testUserAdmin,
				Action:     eventActionCreate,
				ObjectType: testObjectTypeDeployment,
				ObjectName: "cf",
				Timestamp:  1234567890,
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	events, err := client.Events().List(ctx, nil)
	require.NoError(t, err)
	require.Len(t, events, 1)

	assert.Equal(t, "1", events[0].ID)
	assert.Equal(t, testUserAdmin, events[0].User)
	assert.Equal(t, eventActionCreate, events[0].Action)
	assert.Equal(t, testObjectTypeDeployment, events[0].ObjectType)
	assert.Equal(t, "cf", events[0].ObjectName)
	assert.Equal(t, int64(1234567890), events[0].Timestamp)
}

func TestEventsClient_ListWithOptions(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/events", req.URL.Path)
		assert.Equal(t, "cf", req.URL.Query().Get(deploymentQueryKey))
		assert.Equal(t, eventActionCreate, req.URL.Query().Get("action"))

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, []boshapi.Event{
			{
				ID:         "1",
				User:       testUserAdmin,
				Action:     eventActionCreate,
				ObjectType: testObjectTypeDeployment,
				ObjectName: "cf",
				Timestamp:  1234567890,
			},
		})
	})
	defer cleanup()

	ctx := context.Background()
	events, err := client.Events().List(ctx, &boshapi.EventListOptions{
		Deployment: "cf",
		Action:     eventActionCreate,
	})
	require.NoError(t, err)
	require.Len(t, events, 1)

	assert.Equal(t, "1", events[0].ID)
	assert.Equal(t, eventActionCreate, events[0].Action)
}

func TestEventsClient_Get(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "/events/1", req.URL.Path)

		writer.Header().Set("Content-Type", "application/json")
		writeJSON(t, writer, boshapi.Event{
			ID:         "1",
			User:       testUserAdmin,
			Action:     eventActionCreate,
			ObjectType: testObjectTypeDeployment,
			ObjectName: "cf",
			Timestamp:  1234567890,
		})
	})
	defer cleanup()

	ctx := context.Background()
	event, err := client.Events().Get(ctx, "1")
	require.NoError(t, err)

	assert.Equal(t, "1", event.ID)
	assert.Equal(t, testUserAdmin, event.User)
	assert.Equal(t, eventActionCreate, event.Action)
	assert.Equal(t, testObjectTypeDeployment, event.ObjectType)
	assert.Equal(t, "cf", event.ObjectName)
	assert.Equal(t, int64(1234567890), event.Timestamp)
}

func TestEventsClient_Create(t *testing.T) {
	t.Parallel()

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/events", req.URL.Path)

		var body map[string]interface{}
		err := json.NewDecoder(req.Body).Decode(&body)
		assert.NoError(t, err)

		assert.Equal(t, eventActionCreate, body["action"])
		assert.Equal(t, testObjectTypeDeployment, body["object_type"])

		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusOK)
		writeString(t, writer, "{}")
	})
	defer cleanup()

	ctx := context.Background()
	err := client.Events().Create(ctx, &boshapi.CreateEventRequest{
		Action:     eventActionCreate,
		ObjectType: testObjectTypeDeployment,
		ObjectName: "cf",
	})
	require.NoError(t, err)
}

func TestEventsClient_CreateSendsTheTimestampAsAString(t *testing.T) {
	t.Parallel()

	var body map[string]any

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.NoError(t, json.NewDecoder(req.Body).Decode(&body))

		writeString(t, writer, "{}")
	})
	defer cleanup()

	err := client.Events().Create(context.Background(), &boshapi.CreateEventRequest{
		Timestamp:  1234567890,
		Action:     eventActionCreate,
		ObjectType: testObjectTypeDeployment,
		ObjectName: "cf",
	})
	require.NoError(t, err)
	assert.Equal(t, "1234567890", body["timestamp"])
	assert.Equal(t, "cf", body["object_name"])
}

func TestEventsClient_CreateWithoutATimestampSendsNone(t *testing.T) {
	t.Parallel()

	var body map[string]any

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.NoError(t, json.NewDecoder(req.Body).Decode(&body))

		writeString(t, writer, "{}")
	})
	defer cleanup()

	err := client.Events().Create(context.Background(), &boshapi.CreateEventRequest{
		Action:     eventActionCreate,
		ObjectType: testObjectTypeDeployment,
		ObjectName: "cf",
	})
	require.NoError(t, err)
	assert.NotContains(t, body, "timestamp")
}

func TestEventsClient_CreateRefusesARequestMissingARequiredField(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		req   *boshapi.CreateEventRequest
		field string
	}{
		"nil request":    {nil, "request"},
		"no action":      {&boshapi.CreateEventRequest{ObjectType: testObjectTypeDeployment, ObjectName: "cf"}, "Action"},
		"no object type": {&boshapi.CreateEventRequest{Action: eventActionCreate, ObjectName: "cf"}, "ObjectType"},
		"no object name": {&boshapi.CreateEventRequest{Action: eventActionCreate, ObjectType: testObjectTypeDeployment}, "ObjectName"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var requests atomic.Int32

			client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
				requests.Add(1)
				writeString(t, writer, "{}")
			})
			defer cleanup()

			err := client.Events().Create(context.Background(), tc.req)
			require.ErrorIs(t, err, boshapi.ErrEventFieldRequired)
			assert.Contains(t, err.Error(), tc.field)
			assert.EqualValues(t, 0, requests.Load())
		})
	}
}

func TestEventsClient_CreateSendsOnlyTheFieldsTheDirectorReads(t *testing.T) {
	t.Parallel()

	var body map[string]any

	client, cleanup := setupTestClient(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.NoError(t, json.NewDecoder(req.Body).Decode(&body))

		writeString(t, writer, "{}")
	})
	defer cleanup()

	err := client.Events().Create(context.Background(), &boshapi.CreateEventRequest{
		Timestamp:      1234567890,
		Action:         eventActionCreate,
		ObjectType:     testObjectTypeDeployment,
		ObjectName:     "cf",
		DeploymentName: "cf",
		Instance:       "web/0",
		Context:        map[string]interface{}{"reason": "test"},
		Error:          "boom",
	})
	require.NoError(t, err)

	keys := make([]string, 0, len(body))
	for key := range body {
		keys = append(keys, key)
	}

	assert.ElementsMatch(t, []string{
		"timestamp", "action", "object_type", "object_name",
		"deployment", "instance", "context", "error",
	}, keys)
}
