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

func TestReleaseDetailHasNoName(t *testing.T) {
	t.Parallel()

	// GET /releases/<name> answers packages, jobs, and versions and never
	// the name, so a Name field could only ever be empty.
	assert.False(t, hasField(boshapi.ReleaseDetail{}, "Name"))
}
