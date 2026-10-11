package http_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

// writeString writes value to writer, failing the test on error.
func writeString(tb testing.TB, writer http.ResponseWriter, value string) {
	tb.Helper()

	_, err := fmt.Fprint(writer, value)
	assert.NoError(tb, err)
}
