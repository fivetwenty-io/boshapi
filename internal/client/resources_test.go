package client_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	. "github.com/fivetwenty-io/boshapi/internal/client"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	// downloadLimit bounds every wait in these tests. It is far longer than
	// any step should take, so a loaded machine never trips it, and it only
	// turns a hang into a failure.
	downloadLimit = 30 * time.Second

	blobstoreID = "9b3a7c1e-5d3f-4c0e-8f7a-1a2b3c4d5e6f"

	downloadToken = "test-token"

	// retriesForDownloads lets a download retry an answer that comes before
	// its body, with a backoff short enough to cost nothing.
	retriesForDownloads = 5
)

// downloadClient builds a client for the server that retries a request that
// is safe to resend, with a 1ms backoff.
func downloadClient(t *testing.T, server *httptest.Server, config boshapi.Config) *Client {
	t.Helper()

	config.DirectorURL = server.URL
	if config.AccessToken == "" && config.ClientID == "" {
		config.AccessToken = downloadToken
	}

	config.RetryMax = retriesForDownloads
	config.RetryWaitMin = time.Millisecond
	config.RetryWaitMax = time.Millisecond

	client, err := New(context.Background(), &config)
	require.NoError(t, err)

	return client
}

// serve starts a server for handler and counts the requests that reach it.
func serve(t *testing.T, handler http.HandlerFunc) (*httptest.Server, *atomic.Int32) {
	t.Helper()

	var hits atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		hits.Add(1)
		handler(writer, req)
	}))
	t.Cleanup(server.Close)

	return server, &hits
}

// readAllWithin reads body to its end and gives up after downloadLimit, so a
// body that never ends fails the test rather than hanging it.
func readAllWithin(t *testing.T, body io.Reader) ([]byte, error) {
	t.Helper()

	type result struct {
		data []byte
		err  error
	}

	done := make(chan result, 1)

	go func() {
		data, err := io.ReadAll(body)
		done <- result{data, err}
	}()

	select {
	case got := <-done:
		return got.data, got.err
	case <-time.After(downloadLimit):
		t.Fatal("reading the download did not end")

		return nil, nil
	}
}

func TestDownloadOutlivesHTTPTimeout(t *testing.T) {
	t.Parallel()

	const (
		chunkSize  = 128 * 1024
		chunks     = 8
		chunkDelay = 70 * time.Millisecond
		timeout    = 100 * time.Millisecond
	)

	server, _ := serve(t, func(writer http.ResponseWriter, req *http.Request) {
		flusher, ok := writer.(http.Flusher)
		if !assert.True(t, ok, "the test server must flush") {
			return
		}

		// Send the headers at once, then trickle the body for far longer
		// than HTTPTimeout. The delays only ever make the body slower, so
		// a loaded machine cannot make the test pass for the wrong reason.
		flusher.Flush()

		chunk := make([]byte, chunkSize)
		for index := range chunks {
			if index > 0 {
				select {
				case <-time.After(chunkDelay):
				case <-req.Context().Done():
					return
				}
			}

			_, err := writer.Write(chunk)
			if err != nil {
				return
			}

			flusher.Flush()
		}
	})

	client := downloadClient(t, server, boshapi.Config{HTTPTimeout: timeout})

	ctx, cancel := context.WithTimeout(context.Background(), downloadLimit)
	defer cancel()

	start := time.Now()

	body, err := client.Resources().Download(ctx, blobstoreID)
	require.NoError(t, err)

	defer func() { assert.NoError(t, body.Close()) }()

	data, err := readAllWithin(t, body)
	require.NoError(t, err, "a body that is still arriving must outlive HTTPTimeout")
	assert.Len(t, data, chunkSize*chunks)
	assert.Greater(t, time.Since(start), timeout, "the download must run longer than HTTPTimeout to prove anything")
}

func TestDownloadEndsWithTheContext(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})

	server, _ := serve(t, func(writer http.ResponseWriter, req *http.Request) {
		_, err := writer.Write([]byte("first chunk"))
		assert.NoError(t, err)

		flusher, ok := writer.(http.Flusher)
		if assert.True(t, ok, "the test server must flush") {
			flusher.Flush()
		}

		// Stall the rest of the body until the client hangs up.
		select {
		case <-req.Context().Done():
		case <-release:
		}
	})
	// Cleanups run last in first out, so release runs before server.Close
	// waits for the handler.
	t.Cleanup(func() { close(release) })

	client := downloadClient(t, server, boshapi.Config{})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	body, err := client.Resources().Download(ctx, blobstoreID)
	require.NoError(t, err)

	defer func() { _ = body.Close() }()

	first := make([]byte, len("first chunk"))
	_, err = io.ReadFull(body, first)
	require.NoError(t, err)
	assert.Equal(t, "first chunk", string(first))

	cancel()

	_, err = readAllWithin(t, body)
	require.Error(t, err, "the cancelled context must end the body read")
	require.ErrorIs(t, err, context.Canceled)
	assert.Contains(t, err.Error(), "/resources/"+blobstoreID)
	assert.Contains(t, err.Error(), "context was cancelled")
}

func TestDownloadEndsWithAContextThatEndedBeforeTheAnswer(t *testing.T) {
	t.Parallel()

	server, hits := serve(t, func(http.ResponseWriter, *http.Request) {})
	client := downloadClient(t, server, boshapi.Config{})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := client.Resources().Download(ctx, blobstoreID)
	require.ErrorIs(t, err, context.Canceled)

	var transportErr *boshapi.TransportError

	require.ErrorAs(t, err, &transportErr)
	assert.Equal(t, "/resources/"+blobstoreID, transportErr.Path)
	assert.Zero(t, hits.Load(), "nothing is sent under a context that has ended")
}

func TestDownloadReportsA404AsAnAPIError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		body        string
		code        int
		description string
	}{
		{
			name:        "the director's JSON error",
			body:        `{"code":20000,"description":"Resource '` + blobstoreID + `' was not found in the blobstore"}`,
			code:        20000,
			description: "Resource '" + blobstoreID + "' was not found in the blobstore",
		},
		{
			name:        "a plain text answer",
			body:        "Cannot find resource with id " + blobstoreID + "\n",
			description: "Cannot find resource with id " + blobstoreID,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			server, hits := serve(t, func(writer http.ResponseWriter, req *http.Request) {
				assert.Equal(t, "/resources/"+blobstoreID, req.URL.Path)
				writer.WriteHeader(http.StatusNotFound)
				writeString(t, writer, test.body)
			})
			client := downloadClient(t, server, boshapi.Config{})

			body, err := client.Resources().Download(context.Background(), blobstoreID)
			require.Error(t, err)
			assert.Nil(t, body, "an error answer returns no body to close")

			var apiErr *boshapi.APIError

			require.ErrorAs(t, err, &apiErr)
			assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
			assert.Equal(t, http.MethodGet, apiErr.Method)
			assert.Equal(t, "/resources/"+blobstoreID, apiErr.Path)
			assert.Equal(t, test.code, apiErr.Code)
			assert.Equal(t, test.description, apiErr.Description, "the director's own description")
			assert.Contains(t, err.Error(), blobstoreID, "the error names the blobstore ID")
			assert.Contains(t, err.Error(), test.description)
			assert.EqualValues(t, 1, hits.Load(), "a 404 is not retried")
		})
	}
}

func TestDownloadKeepsAnErrorAnswerAfterTheRetriesRunOut(t *testing.T) {
	t.Parallel()

	server, hits := serve(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusServiceUnavailable)
		writeString(t, writer, "the blobstore is restarting")
	})
	client := downloadClient(t, server, boshapi.Config{})

	_, err := client.Resources().Download(context.Background(), blobstoreID)

	var apiErr *boshapi.APIError

	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusServiceUnavailable, apiErr.StatusCode)
	assert.Equal(t, "the blobstore is restarting", apiErr.Description)
	assert.EqualValues(t, retriesForDownloads+1, hits.Load(), "a read is retried up to RetryMax times")
}

func TestDownloadRetriesAnAnswerThatComesBeforeTheBody(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32

	server, hits := serve(t, func(writer http.ResponseWriter, _ *http.Request) {
		if attempts.Add(1) < 3 {
			writer.WriteHeader(http.StatusBadGateway)

			return
		}

		writeString(t, writer, "the resource")
	})
	client := downloadClient(t, server, boshapi.Config{})

	body, err := client.Resources().Download(context.Background(), blobstoreID)
	require.NoError(t, err)

	defer func() { assert.NoError(t, body.Close()) }()

	data, err := readAllWithin(t, body)
	require.NoError(t, err)
	assert.Equal(t, "the resource", string(data))
	assert.EqualValues(t, 3, hits.Load())
}

func TestDownloadNeverRetriesOnceTheCallerHoldsTheBody(t *testing.T) {
	t.Parallel()

	server, hits := serve(t, func(writer http.ResponseWriter, _ *http.Request) {
		hijacker, ok := writer.(http.Hijacker)
		if !assert.True(t, ok, "the test server must hijack") {
			return
		}

		conn, buffered, err := hijacker.Hijack()
		if !assert.NoError(t, err) {
			return
		}

		// Promise 1000 bytes, deliver 100, and drop the connection.
		_, err = buffered.WriteString("HTTP/1.1 200 OK\r\nContent-Length: 1000\r\n\r\n" + strings.Repeat("x", 100))
		assert.NoError(t, err)
		assert.NoError(t, buffered.Flush())
		assert.NoError(t, conn.Close())
	})
	client := downloadClient(t, server, boshapi.Config{})

	body, err := client.Resources().Download(context.Background(), blobstoreID)
	require.NoError(t, err)

	defer func() { _ = body.Close() }()

	data, err := readAllWithin(t, body)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	assert.Len(t, data, 100, "the caller keeps the bytes that arrived")
	assert.Contains(t, err.Error(), "100 bytes", "the error says how far the download got")
	assert.Contains(t, err.Error(), "/resources/"+blobstoreID)
	assert.Contains(t, err.Error(), "not resent", "the error says nothing was retried")
	assert.EqualValues(t, 1, hits.Load(), "nothing is resent after the body has reached the caller")
}

func TestDownloadSendsTheCredentialsAndEscapesTheID(t *testing.T) {
	t.Parallel()

	server, _ := serve(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Equal(t, http.MethodGet, req.Method)
		assert.Equal(t, "Bearer "+downloadToken, req.Header.Get("Authorization"))
		assert.Equal(t, "/resources/a/b c", req.URL.Path)
		assert.Equal(t, "/resources/a%2Fb%20c", req.URL.EscapedPath())
		writeString(t, writer, "ok")
	})
	client := downloadClient(t, server, boshapi.Config{})

	body, err := client.Resources().Download(context.Background(), "a/b c")
	require.NoError(t, err)

	defer func() { assert.NoError(t, body.Close()) }()

	data, err := readAllWithin(t, body)
	require.NoError(t, err)
	assert.Equal(t, "ok", string(data))
}

func TestDownloadRequiresABlobstoreID(t *testing.T) {
	t.Parallel()

	server, hits := serve(t, func(http.ResponseWriter, *http.Request) {})
	client := downloadClient(t, server, boshapi.Config{})

	for _, id := range []string{"", "  "} {
		_, err := client.Resources().Download(context.Background(), id)
		require.ErrorIs(t, err, boshapi.ErrBlobstoreIDRequired, "id %q", id)
	}

	assert.Zero(t, hits.Load(), "nothing is sent without an ID")
}

func TestDownloadRejectsDotIDsBeforeSending(t *testing.T) {
	t.Parallel()

	server, hits := serve(t, func(http.ResponseWriter, *http.Request) {})
	client := downloadClient(t, server, boshapi.Config{})

	for _, id := range []string{".", ".."} {
		body, err := client.Resources().Download(context.Background(), id)
		require.Error(t, err, "id %q", id)
		assert.Nil(t, body)
		require.ErrorIs(t, err, boshapi.ErrPathSegmentInvalid, "id %q", id)
		assert.Contains(t, err.Error(), fmt.Sprintf("%q", id), "the error names the ID")
		assert.Contains(t, err.Error(), "nothing was sent")
	}

	assert.Zero(t, hits.Load(), "a dot ID would reach another path, so nothing is sent")
}

func TestDownloadSendsAnIDThatOnlyStartsWithDots(t *testing.T) {
	t.Parallel()

	var path atomic.Value

	server, _ := serve(t, func(writer http.ResponseWriter, req *http.Request) {
		path.Store(req.URL.EscapedPath())
		_, err := writer.Write([]byte("ok"))
		assert.NoError(t, err)
	})
	client := downloadClient(t, server, boshapi.Config{})

	body, err := client.Resources().Download(context.Background(), "..a")
	require.NoError(t, err)
	require.NoError(t, body.Close())
	assert.Equal(t, "/resources/..a", path.Load())
}

func TestDownloadReportsAnUnreachableDirector(t *testing.T) {
	t.Parallel()

	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	address := listener.Addr().String()
	require.NoError(t, listener.Close())

	client, err := New(context.Background(), &boshapi.Config{
		DirectorURL: "http://" + address,
		AccessToken: downloadToken,
	})
	require.NoError(t, err)

	_, err = client.Resources().Download(context.Background(), blobstoreID)

	var transportErr *boshapi.TransportError

	require.ErrorAs(t, err, &transportErr)
	assert.False(t, transportErr.Sent)
	assert.Equal(t, "/resources/"+blobstoreID, transportErr.Path)
	assert.Contains(t, err.Error(), blobstoreID)
}

func TestDownloadDoesNotFollowARedirect(t *testing.T) {
	t.Parallel()

	var elsewhere atomic.Int32

	server, _ := serve(t, func(writer http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/elsewhere" {
			elsewhere.Add(1)

			return
		}

		http.Redirect(writer, req, "/elsewhere", http.StatusFound)
	})
	client := downloadClient(t, server, boshapi.Config{})

	_, err := client.Resources().Download(context.Background(), blobstoreID)

	var redirectErr *boshapi.RedirectError

	require.ErrorAs(t, err, &redirectErr)
	assert.Equal(t, http.StatusFound, redirectErr.Status)
	assert.Zero(t, elsewhere.Load(), "a redirect was followed")
}

func TestDownloadRefreshesARejectedToken(t *testing.T) {
	t.Parallel()

	var issued atomic.Int32

	server, _ := serve(t, func(writer http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/oauth/token" {
			writer.Header().Set("Content-Type", "application/json")
			writeString(t, writer, fmt.Sprintf(`{"access_token":"token-%d","token_type":"bearer","expires_in":3600}`,
				issued.Add(1)))

			return
		}

		if req.Header.Get("Authorization") != "Bearer token-2" {
			writer.WriteHeader(http.StatusUnauthorized)

			return
		}

		writeString(t, writer, "the resource")
	})

	client := downloadClient(t, server, boshapi.Config{
		ClientID:     "blacksmith",
		ClientSecret: "secret",
		TokenURL:     server.URL + "/oauth/token",
	})

	body, err := client.Resources().Download(context.Background(), blobstoreID)
	require.NoError(t, err)

	defer func() { assert.NoError(t, body.Close()) }()

	data, err := readAllWithin(t, body)
	require.NoError(t, err)
	assert.Equal(t, "the resource", string(data))
	assert.EqualValues(t, 2, issued.Load(), "the 401 asks for a second token")
}
