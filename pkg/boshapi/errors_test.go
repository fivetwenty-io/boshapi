package boshapi_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	boshhttp "github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// directorAnswers returns the error the HTTP client builds when a director
// answers GET /probe with the given status and body.
func directorAnswers(t *testing.T, status int, body string) error {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(status)
		_, err := writer.Write([]byte(body))
		assert.NoError(t, err)
	}))
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)
	_, err := client.Get(context.Background(), "/probe", nil)
	require.Error(t, err)

	return err
}

func TestIsNotFoundMatchesDeploymentNotFoundCode(t *testing.T) {
	t.Parallel()

	err := directorAnswers(t, http.StatusNotFound,
		`{"code":70000,"description":"Deployment 'x' doesn't exist"}`)

	assert.True(t, boshapi.IsNotFound(err))
	assert.False(t, boshapi.IsRouteNotFound(err))
}

func TestIsNotFoundIgnoresAPlainEndpoint404(t *testing.T) {
	t.Parallel()

	err := directorAnswers(t, http.StatusNotFound, "Endpoint '/tasks/42' not found.")

	assert.False(t, boshapi.IsNotFound(err))
}

func TestIsRouteNotFoundMatchesAPlainEndpoint404(t *testing.T) {
	t.Parallel()

	err := directorAnswers(t, http.StatusNotFound, "Endpoint '/tasks/42' not found.")

	assert.True(t, boshapi.IsRouteNotFound(err))

	var apiErr *boshapi.APIError
	require.True(t, errors.As(err, &apiErr))
	assert.Equal(t, "Endpoint '/tasks/42' not found.", apiErr.Description)
}

func TestIsUnauthorizedAndForbiddenMatchABareStatus(t *testing.T) {
	t.Parallel()

	bare401 := directorAnswers(t, http.StatusUnauthorized, "")
	bare403 := directorAnswers(t, http.StatusForbidden, "")

	assert.True(t, boshapi.IsUnauthorized(bare401))
	assert.False(t, boshapi.IsForbidden(bare401))
	assert.True(t, boshapi.IsForbidden(bare403))
	assert.False(t, boshapi.IsUnauthorized(bare403))
}

func TestIsUnauthorizedAndForbiddenStillMatchTheJSONCode(t *testing.T) {
	t.Parallel()

	assert.True(t, boshapi.IsUnauthorized(directorAnswers(t, http.StatusUnauthorized,
		`{"code":10000,"description":"Not authenticated"}`)))
	assert.True(t, boshapi.IsForbidden(directorAnswers(t, http.StatusForbidden,
		`{"code":10001,"description":"Not authorized"}`)))
}

func TestConfigNotFoundErrorIsNotFound(t *testing.T) {
	t.Parallel()

	err := fmt.Errorf("getting config: %w", &boshapi.ConfigNotFoundError{ID: "7"})

	assert.True(t, boshapi.IsNotFound(err))
	assert.ErrorIs(t, err, boshapi.ErrNotFound)
	assert.False(t, boshapi.IsRouteNotFound(err))
}
