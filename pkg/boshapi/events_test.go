package boshapi_test

import (
	"encoding/json"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The director reads the timestamp of a new event as a string, so the request
// encodes it as one, and decoding the encoded request must give the same
// request back.
func TestCreateEventRequestRoundTripsThroughJSON(t *testing.T) {
	t.Parallel()

	original := boshapi.CreateEventRequest{
		Timestamp:      1234567890,
		Action:         "create",
		ObjectType:     "deployment",
		ObjectName:     "cf",
		DeploymentName: "cf",
		Instance:       "web/0",
		Context:        map[string]interface{}{"reason": "test"},
		Error:          "boom",
	}

	encoded, err := json.Marshal(original)
	require.NoError(t, err)
	assert.JSONEq(t, `{"timestamp":"1234567890","action":"create","object_type":"deployment",`+
		`"object_name":"cf","deployment":"cf","instance":"web/0","context":{"reason":"test"},"error":"boom"}`,
		string(encoded))

	var decoded boshapi.CreateEventRequest

	require.NoError(t, json.Unmarshal(encoded, &decoded))
	assert.Equal(t, original, decoded)
}

func TestCreateEventRequestLeavesOutAZeroTimestamp(t *testing.T) {
	t.Parallel()

	encoded, err := json.Marshal(boshapi.CreateEventRequest{Action: "create", ObjectType: "deployment", ObjectName: "cf"})
	require.NoError(t, err)
	assert.JSONEq(t, `{"action":"create","object_type":"deployment","object_name":"cf"}`, string(encoded))

	var decoded boshapi.CreateEventRequest

	require.NoError(t, json.Unmarshal(encoded, &decoded))
	assert.Zero(t, decoded.Timestamp)
}

// AfterTime has been a public field since before it was ever sent. It is a
// deprecated alias of After, and After wins when both are set.
func TestEventListOptionsSendsAfterTimeOnlyWhenAfterIsEmpty(t *testing.T) {
	t.Parallel()

	alias := (&boshapi.EventListOptions{AfterTime: "2026-01-01"}).ToValues()
	assert.Equal(t, "2026-01-01", alias.Get("after_time"))

	both := (&boshapi.EventListOptions{After: "2026-02-02", AfterTime: "2026-01-01"}).ToValues()
	assert.Equal(t, []string{"2026-02-02"}, both["after_time"])

	none := (&boshapi.EventListOptions{}).ToValues()
	assert.False(t, none.Has("after_time"))
}
