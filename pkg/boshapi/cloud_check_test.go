package boshapi_test

import (
	"reflect"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
)

// TestScanAndFixTypesCarryNoJSONTags checks that ScanAndFixRequest and
// ScanAndFixJob have no JSON tags, since ScanAndFix builds the jobs object
// itself and nothing encodes the structs, so a tag would suggest a wire format
// that is never sent.
func TestScanAndFixTypesCarryNoJSONTags(t *testing.T) {
	t.Parallel()

	for _, structType := range []reflect.Type{
		reflect.TypeOf(boshapi.ScanAndFixRequest{}),
		reflect.TypeOf(boshapi.ScanAndFixJob{}),
	} {
		for i := range structType.NumField() {
			field := structType.Field(i)

			assert.Empty(t, field.Tag.Get("json"), "%s.%s must carry no json tag", structType.Name(), field.Name)
		}
	}
}
