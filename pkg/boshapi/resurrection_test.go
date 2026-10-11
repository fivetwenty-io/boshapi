package boshapi_test

import (
	"encoding/json"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResurrectionStateEncodesTheDocumentTheDirectorSends(t *testing.T) {
	t.Parallel()

	running, err := json.Marshal(boshapi.ResurrectionState{Paused: false})
	require.NoError(t, err)
	assert.JSONEq(t, `{"resurrection":true}`, string(running))

	paused, err := json.Marshal(boshapi.ResurrectionState{Paused: true})
	require.NoError(t, err)
	assert.JSONEq(t, `{"resurrection":false}`, string(paused))
}

func TestResurrectionStateSurvivesAJSONRoundTrip(t *testing.T) {
	t.Parallel()

	for _, paused := range []bool{false, true} {
		encoded, err := json.Marshal(boshapi.ResurrectionState{Paused: paused})
		require.NoError(t, err)

		var decoded boshapi.ResurrectionState

		require.NoError(t, json.Unmarshal(encoded, &decoded))
		assert.Equal(t, paused, decoded.Paused)
	}
}
