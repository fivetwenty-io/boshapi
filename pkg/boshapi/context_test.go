package boshapi_test

import (
	"context"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
)

func TestContextIDRoundTrips(t *testing.T) {
	t.Parallel()

	assert.Empty(t, boshapi.ContextIDFrom(context.Background()))
	assert.Equal(t, "abc", boshapi.ContextIDFrom(boshapi.WithContextID(context.Background(), "abc")))
}

func TestWithContextIDPanicsOnAnEmptyID(t *testing.T) {
	t.Parallel()

	assert.Panics(t, func() { boshapi.WithContextID(context.Background(), "") })
}
