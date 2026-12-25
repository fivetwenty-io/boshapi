package http_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	boshhttp "github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// queryRecorder answers 200 and keeps the query of the last request.
func queryRecorder(t *testing.T) (*httptest.Server, func() url.Values) {
	t.Helper()

	var (
		mutex sync.Mutex
		last  url.Values
	)

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		mutex.Lock()
		last = req.URL.Query()
		mutex.Unlock()

		writer.Header().Set("Content-Type", "application/json")
		_, err := writer.Write([]byte(`{}`))
		assert.NoError(t, err)
	}))

	return server, func() url.Values {
		mutex.Lock()
		defer mutex.Unlock()

		return last
	}
}

func TestEveryValueOfARepeatedQueryKeyIsSent(t *testing.T) {
	t.Parallel()

	server, last := queryRecorder(t)
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)
	query := url.Values{"azs[]": {"z1", "z2"}, "plain": {"x"}}
	ctx := context.Background()

	calls := map[string]func() error{
		"Get": func() error {
			_, err := client.Get(ctx, "/p", query)

			return err
		},
		"GetStartingTask": func() error {
			_, err := client.GetStartingTask(ctx, "/p", query)

			return err
		},
		"PostWithQuery": func() error {
			_, err := client.PostWithQuery(ctx, "/p", nil, query)

			return err
		},
		"PostYAML": func() error {
			_, err := client.PostYAML(ctx, "/p", "a: b", query)

			return err
		},
		"PutYAML": func() error {
			_, err := client.PutYAML(ctx, "/p", "a: b", query)

			return err
		},
		"PutWithQuery": func() error {
			_, err := client.PutWithQuery(ctx, "/p", nil, query)

			return err
		},
		"DeleteWithQuery": func() error {
			_, err := client.DeleteWithQuery(ctx, "/p", query)

			return err
		},
		"GetStream": func() error {
			body, err := client.GetStream(ctx, "/p", query)
			if err != nil {
				return err
			}
			defer func() { _ = body.Close() }()

			_, err = io.Copy(io.Discard, body)

			return err
		},
	}

	for name, call := range calls {
		require.NoError(t, call(), name)
		assert.Equal(t, []string{"z1", "z2"}, last()["azs[]"], name)
		assert.Equal(t, []string{"x"}, last()["plain"], name)
	}
}

func TestSingleValuedQueriesAreSentAsBefore(t *testing.T) {
	t.Parallel()

	server, last := queryRecorder(t)
	defer server.Close()

	client := boshhttp.NewClient(server.URL, nil)
	ctx := context.Background()

	_, err := client.Get(ctx, "/p", url.Values{"a": {"1"}, "b": {"two words"}, "empty": {""}, "none": {}})
	require.NoError(t, err)
	assert.Equal(t, url.Values{"a": {"1"}, "b": {"two words"}, "empty": {""}}, last())

	_, err = client.Get(ctx, "/p", nil)
	require.NoError(t, err)
	assert.Empty(t, last())
}
