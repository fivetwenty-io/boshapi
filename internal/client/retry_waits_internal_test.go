package client

import (
	"reflect"
	"testing"
	"time"

	"github.com/fivetwenty-io/boshapi/internal/constants"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRetryWaitsComeFromTheConfigOrTheDefaults(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		config           boshapi.Config
		waitMin, waitMax time.Duration
	}{
		"unset": {
			waitMin: constants.DefaultRetryWaitMin, waitMax: constants.DefaultRetryWaitMax,
		},
		"minimum only": {
			config:  boshapi.Config{RetryWaitMin: 2 * time.Second},
			waitMin: 2 * time.Second, waitMax: constants.DefaultRetryWaitMax,
		},
		"maximum only": {
			config:  boshapi.Config{RetryWaitMax: time.Minute},
			waitMin: constants.DefaultRetryWaitMin, waitMax: time.Minute,
		},
		"both": {
			config:  boshapi.Config{RetryWaitMin: time.Millisecond, RetryWaitMax: time.Hour},
			waitMin: time.Millisecond, waitMax: time.Hour,
		},
		"negative": {
			config:  boshapi.Config{RetryWaitMin: -time.Second, RetryWaitMax: -time.Second},
			waitMin: constants.DefaultRetryWaitMin, waitMax: constants.DefaultRetryWaitMax,
		},
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			waitMin, waitMax := retryWaits(&test.config)

			assert.Equal(t, test.waitMin, waitMin, "minimum")
			assert.Equal(t, test.waitMax, waitMax, "maximum")
		})
	}
}

// The retry clients are private to the HTTP package, so their bounds are read
// by reflection. Observing them from outside would take timing a backoff.
func TestRetryBoundsReachEveryRetryClient(t *testing.T) {
	t.Parallel()

	const (
		retries = 7
		waitMin = 3 * time.Second
		waitMax = 4 * time.Second
	)

	director, err := New(t.Context(), &boshapi.Config{
		DirectorURL:  "https://director.example:25555",
		RetryMax:     retries,
		RetryWaitMin: waitMin,
		RetryWaitMax: waitMax,
	})
	require.NoError(t, err)

	for _, name := range []string{"httpClient", "taskClient", "streamClient"} {
		retryClient := reflect.ValueOf(director.httpClient).Elem().FieldByName(name)
		require.True(t, retryClient.IsValid(), "the HTTP client has no field %s", name)

		fields := retryClient.Elem()

		assert.EqualValues(t, retries, fields.FieldByName("RetryMax").Int(), name)
		assert.Equal(t, waitMin, time.Duration(fields.FieldByName("RetryWaitMin").Int()), name)
		assert.Equal(t, waitMax, time.Duration(fields.FieldByName("RetryWaitMax").Int()), name)
	}
}
