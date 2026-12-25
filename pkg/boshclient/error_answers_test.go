package boshclient_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/fivetwenty-io/boshapi/pkg/boshclient"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// smallCap is a MaxResponseBytes shorter than the error answers in the tests.
const smallCap = 64

func newDirector(t *testing.T, config boshapi.Config) boshapi.Client {
	t.Helper()

	director, err := boshclient.New(context.Background(), &config)
	require.NoError(t, err)

	return director
}

// answering starts a server that answers every request with status and body.
func answering(t *testing.T, status int, body string) (*httptest.Server, *atomic.Int32) {
	t.Helper()

	var hits atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		hits.Add(1)
		writer.WriteHeader(status)
		writeString(t, writer, strings.ReplaceAll(body, "{authorization}", req.Header.Get("Authorization")))
	}))
	t.Cleanup(server.Close)

	return server, &hits
}

func TestMaxResponseBytesKeepsTheCodeOfAnErrorAnswer(t *testing.T) {
	t.Parallel()

	server, _ := answering(t, http.StatusNotFound,
		`{"code":70000,"description":"Deployment 'a-deployment-name-that-is-long' doesn't exist"}`)

	_, err := newDirector(t, boshapi.Config{DirectorURL: server.URL, MaxResponseBytes: smallCap}).
		Deployments().Get(context.Background(), "a-deployment-name-that-is-long")

	assert.True(t, boshapi.IsNotFound(err), "got %v", err)
	assert.False(t, boshapi.IsRouteNotFound(err))
	assert.Contains(t, err.Error(), "doesn't exist")
}

func TestMaxResponseBytesKeepsAScopeDenialFromRefreshingTheToken(t *testing.T) {
	t.Parallel()

	uaa, tokens := answering(t, http.StatusOK, `{"access_token":"token","expires_in":3600}`)
	server, hits := answering(t, http.StatusUnauthorized,
		`{"code":600000,"description":"Require one of the scopes: bosh.admin, bosh.uuid.admin, bosh.read"}`)

	_, err := newDirector(t, boshapi.Config{
		DirectorURL: server.URL, TokenURL: uaa.URL, ClientID: testClientID, ClientSecret: testClientSecret,
		MaxResponseBytes: smallCap,
	}).Deployments().List(context.Background(), nil)

	assert.True(t, boshapi.IsForbidden(err), "got %v", err)
	assert.False(t, boshapi.IsUnauthorized(err))
	assert.EqualValues(t, 1, hits.Load(), "a scope denial is not resent")
	assert.EqualValues(t, 1, tokens.Load(), "a scope denial asks for no new token")
}

func TestMaxResponseBytesNeverCutsATokenThatAnErrorAnswerEchoes(t *testing.T) {
	t.Parallel()

	server, _ := answering(t, http.StatusBadRequest, "<pre>Authorization: {authorization}</pre>")

	_, err := newDirector(t, boshapi.Config{
		DirectorURL: server.URL, AccessToken: "SECRETTOKEN-" + strings.Repeat("x", 200), MaxResponseBytes: 128,
	}).Deployments().List(context.Background(), nil)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "SECRETTOKEN")
	assert.Contains(t, err.Error(), "[REDACTED]</pre>")
}

func TestMaxResponseBytesKeepsALongDiffErrorWhole(t *testing.T) {
	t.Parallel()

	message := strings.Repeat("e", 60*1024)
	server, _ := answering(t, http.StatusBadRequest, `{"diff":[],"error":"`+message+`"}`)

	_, err := newDirector(t, boshapi.Config{DirectorURL: server.URL, MaxResponseBytes: smallCap}).
		CloudConfigs().Diff(context.Background(), "a: b", nil)

	var diffErr *boshapi.DiffError

	require.ErrorAs(t, err, &diffErr)
	assert.Equal(t, message, diffErr.Message)
}

// rawServer accepts connections, reads the start of a request from each one,
// writes answer, and closes the connection.
func rawServer(t *testing.T, answer func(attempt int32) string) (string, *atomic.Int32) {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	var hits atomic.Int32

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			go func() {
				defer func() { _ = conn.Close() }()

				_, _ = conn.Read(make([]byte, 64*1024))
				_, _ = io.WriteString(conn, answer(hits.Add(1)))
			}()
		}
	}()

	return "http://" + listener.Addr().String(), &hits
}

func TestABrokenRedirectBodyKeepsTheTaskID(t *testing.T) {
	t.Parallel()

	directorURL, _ := rawServer(t, func(int32) string {
		return "HTTP/1.1 302 Found\r\nLocation: /tasks/42\r\nContent-Length: 100\r\n\r\nshort"
	})

	task, err := newDirector(t, boshapi.Config{DirectorURL: directorURL}).
		Deployments().Delete(context.Background(), "cf", nil)
	require.NoError(t, err)
	assert.Equal(t, 42, task.ID)
}

func TestABrokenErrorBodyKeepsTheAnswer(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		answer    string
		notFound  bool
		forbidden bool
		route     bool
	}{
		"plain text":                      {answer: "400 Bad Request\r\nContent-Length: 100\r\n\r\nshort"},
		"a code before the break":         {answer: "404 Not Found\r\nContent-Length: 100\r\n\r\n" + `{"code":70000,"description":"Deploy`, notFound: true},
		"a scope denial":                  {answer: "401 Unauthorized\r\nContent-Length: 100\r\n\r\n" + `{"code":600000,"desc`, forbidden: true},
		"a code that is itself cut":       {answer: "404 Not Found\r\nContent-Length: 100\r\n\r\n" + `{"code":7000`, route: true},
		"a body that breaks at its start": {answer: "404 Not Found\r\nContent-Length: 100\r\n\r\n", route: true},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			directorURL, _ := rawServer(t, func(int32) string { return "HTTP/1.1 " + test.answer })

			_, err := newDirector(t, boshapi.Config{DirectorURL: directorURL}).
				Deployments().Delete(context.Background(), "cf", nil)

			var apiErr *boshapi.APIError

			require.ErrorAs(t, err, &apiErr)
			assert.False(t, boshapi.IsOutcomeUnknown(err), "the director refused the request")
			assert.Equal(t, test.notFound, boshapi.IsNotFound(err))
			assert.Equal(t, test.forbidden, boshapi.IsForbidden(err))
			assert.Equal(t, test.route, boshapi.IsRouteNotFound(err))
		})
	}
}

func TestABroken401BodyStillReplacesTheToken(t *testing.T) {
	t.Parallel()

	uaa, tokens := answering(t, http.StatusOK, `{"access_token":"token","expires_in":3600}`)
	directorURL, hits := rawServer(t, func(attempt int32) string {
		if attempt == 1 {
			return "HTTP/1.1 401 Unauthorized\r\nContent-Length: 100\r\n\r\nNot auth"
		}

		return "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\n[]"
	})

	_, err := newDirector(t, boshapi.Config{
		DirectorURL: directorURL, TokenURL: uaa.URL, ClientID: testClientID, ClientSecret: testClientSecret,
	}).Deployments().List(context.Background(), nil)
	require.NoError(t, err)
	assert.EqualValues(t, 2, hits.Load())
	assert.EqualValues(t, 2, tokens.Load())
}

func TestABrokenSuccessBodyIsStillATransportError(t *testing.T) {
	t.Parallel()

	directorURL, _ := rawServer(t, func(int32) string {
		return "HTTP/1.1 200 OK\r\nContent-Length: 100\r\n\r\n["
	})

	_, err := newDirector(t, boshapi.Config{DirectorURL: directorURL}).Deployments().List(context.Background(), nil)

	var transportErr *boshapi.TransportError

	require.ErrorAs(t, err, &transportErr)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
}

// stallingServer answers with status and the start of a body, and then holds
// the rest of the body until the test ends.
func stallingServer(t *testing.T, status int, start string) *httptest.Server {
	t.Helper()

	release := make(chan struct{})

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)

		writer.WriteHeader(status)
		writeString(t, writer, start)
		writer.(http.Flusher).Flush() //nolint:forcetypeassert // httptest's writer flushes

		select {
		case <-release:
		case <-req.Context().Done():
		}
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })

	return server
}

func TestHTTPTimeoutBoundsTheBodiesTheClientReadsItself(t *testing.T) {
	t.Parallel()

	calls := map[string]func(context.Context, boshapi.Client) error{
		"download": func(ctx context.Context, director boshapi.Client) error {
			_, err := director.Resources().Download(ctx, "abc")

			return err //nolint:wrapcheck // the test reads the client's own error
		},
		"upload": func(ctx context.Context, director boshapi.Client) error {
			_, err := director.Releases().UploadFile(ctx, &boshapi.UploadReleaseFileOptions{
				Body: strings.NewReader("abc"), Size: 3,
			})

			return err //nolint:wrapcheck // the test reads the client's own error
		},
	}

	tests := map[string]struct {
		status   int
		start    string
		retryMax int
	}{
		"a refusal":                       {status: http.StatusBadRequest, start: "part"},
		"a retried status":                {status: http.StatusServiceUnavailable, start: "part"},
		"a retried status, sent again":    {status: http.StatusServiceUnavailable, start: "part", retryMax: 1},
		"a long answer that then stalls":  {status: http.StatusServiceUnavailable, start: strings.Repeat("x", 128*1024), retryMax: 1},
		"a long refusal that then stalls": {status: http.StatusBadRequest, start: strings.Repeat("x", 128*1024)},
	}

	for callName, call := range calls {
		for name, test := range tests {
			t.Run(callName+", "+name, func(t *testing.T) {
				t.Parallel()

				director := newDirector(t, boshapi.Config{
					DirectorURL: stallingServer(t, test.status, test.start).URL,
					HTTPTimeout: 200 * time.Millisecond,
					RetryMax:    test.retryMax, RetryWaitMin: time.Millisecond, RetryWaitMax: time.Millisecond,
				})

				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()

				err := call(ctx, director)
				require.NoError(t, ctx.Err(), "only the caller's deadline ended the call")

				var apiErr *boshapi.APIError

				require.ErrorAs(t, err, &apiErr)
				assert.Equal(t, test.status, apiErr.StatusCode)
				assert.Contains(t, apiErr.Description, test.start[:4], "the part that arrived is kept")
			})
		}
	}

	t.Run("an upload's success body", func(t *testing.T) {
		t.Parallel()

		director := newDirector(t, boshapi.Config{
			DirectorURL: stallingServer(t, http.StatusOK, "part").URL, HTTPTimeout: 200 * time.Millisecond,
		})

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		err := calls["upload"](ctx, director)
		require.NoError(t, ctx.Err(), "only the caller's deadline ended the call")

		var transportErr *boshapi.TransportError

		require.ErrorAs(t, err, &transportErr)
		assert.True(t, transportErr.Timeout, "got %v", err)
		assert.True(t, boshapi.IsOutcomeUnknown(err))
	})
}

var errChecksum = errors.New("checksum mismatch")

// endErrorReader returns its last bytes together with errChecksum, as a
// reader that verifies a checksum does.
type endErrorReader struct {
	data []byte
}

func (r *endErrorReader) Read(p []byte) (int, error) {
	count := copy(p, r.data)

	r.data = r.data[count:]
	if len(r.data) == 0 {
		return count, errChecksum
	}

	return count, nil
}

func TestAnUploadWhoseReaderFailsAfterTheLastByteHasAnUnknownOutcome(t *testing.T) {
	t.Parallel()

	const size = 256 * 1024

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)

		writer.Header().Set("Location", "/tasks/7")
		writer.WriteHeader(http.StatusFound)
	}))
	defer server.Close()

	_, err := newDirector(t, boshapi.Config{DirectorURL: server.URL}).Releases().UploadFile(context.Background(),
		&boshapi.UploadReleaseFileOptions{Body: &endErrorReader{data: bytes.Repeat([]byte("x"), size)}, Size: size})
	require.ErrorIs(t, err, errChecksum)

	var transportErr *boshapi.TransportError

	require.ErrorAs(t, err, &transportErr)
	assert.False(t, transportErr.BodyCutShort)
	assert.True(t, boshapi.IsOutcomeUnknown(err), "the director can have started the task")

	// One byte short of the size, the director cannot have the whole upload.
	_, err = newDirector(t, boshapi.Config{DirectorURL: server.URL}).Releases().UploadFile(context.Background(),
		&boshapi.UploadReleaseFileOptions{Body: &endErrorReader{data: bytes.Repeat([]byte("x"), size-1)}, Size: size})
	require.ErrorIs(t, err, errChecksum)
	require.ErrorAs(t, err, &transportErr)
	assert.True(t, transportErr.BodyCutShort)
	assert.False(t, boshapi.IsOutcomeUnknown(err))
}
