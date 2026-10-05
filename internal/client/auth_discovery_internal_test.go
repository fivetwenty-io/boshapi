package client

import (
	"context"
	"testing"

	"github.com/fivetwenty-io/boshapi/internal/auth"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// endedContextTries is how often the test repeats a call that, without the
// ended-context checks, wins a coin toss between the slot and the context.
const endedContextTries = 50

func TestEndedContextNeverTakesTheDiscoverySlotWithAStoredState(t *testing.T) {
	t.Parallel()

	discovery := newAuthDiscovery(discoveryConfig{
		director: "https://director.example:25555",
		readInfo: func(context.Context) (*boshapi.Info, error) {
			t.Error("a stored state needs no discovery")

			return &boshapi.Info{}, nil
		},
	})
	discovery.state.Store(&auth.Credentials{Tokens: auth.StaticToken("stored")})

	ended, cancel := context.WithCancel(context.Background())
	cancel()

	for try := range endedContextTries {
		err := discovery.acquire(ended)
		require.ErrorIs(t, err, context.Canceled, "try %d took the slot", try)

		var authErr *boshapi.AuthError

		require.ErrorAs(t, err, &authErr)
		assert.Equal(t, boshapi.AuthStageDiscovery, authErr.Stage)
	}

	// No try kept the slot, so a live caller takes it at once.
	require.NoError(t, discovery.acquire(context.Background()))
	discovery.release()
}
