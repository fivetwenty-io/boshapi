package http_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

// writeJSON encodes value as JSON to writer, failing the test on error.
func writeJSON(tb testing.TB, writer http.ResponseWriter, value any) {
	tb.Helper()
	assert.NoError(tb, json.NewEncoder(writer).Encode(value))
}

// writeString writes value to writer, failing the test on error.
func writeString(tb testing.TB, writer http.ResponseWriter, value string) {
	tb.Helper()

	_, err := fmt.Fprint(writer, value)
	assert.NoError(tb, err)
}
