package boshapi_test

import (
	"reflect"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
)

func hasField(value any, name string) bool {
	_, found := reflect.TypeOf(value).FieldByName(name)

	return found
}

func TestInstanceAndVMDetailsHaveNoPerInstanceResurrectionFlag(t *testing.T) {
	t.Parallel()

	// The director dropped the per-instance column, so no instance or VM
	// answer carries the flag. Resurrection().Get reports the global state.
	assert.False(t, hasField(boshapi.Instance{}, "ResurrectionPaused"))
	assert.False(t, hasField(boshapi.VMDetails{}, "ResurrectionPaused"))
}
