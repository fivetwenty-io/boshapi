package auth_test

import (
	"context"
	"testing"
	"time"

	"github.com/fivetwenty-io/boshapi/internal/auth"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// passedDeadline is a context whose deadline has passed but whose timer has
// not fired yet, so Err still returns nil.
type passedDeadline struct {
	context.Context //nolint:containedctx // the type is itself a context
}

func (passedDeadline) Deadline() (time.Time, bool) {
	return time.Now().Add(-time.Second), true
}

func TestFailuresKeepsNoneThatItsCallersDeadlineCaused(t *testing.T) {
	t.Parallel()

	var failures auth.Failures

	mark := failures.Mark()
	failures.Record(passedDeadline{context.Background()}, boshapi.ErrInvalidAuthConfig)

	require.NoError(t, failures.Since(context.Background(), mark))

	failures.Record(context.Background(), boshapi.ErrInvalidAuthConfig)

	assert.ErrorIs(t, failures.Since(context.Background(), mark), boshapi.ErrInvalidAuthConfig)
}
