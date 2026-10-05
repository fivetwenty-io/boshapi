package http_test

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fivetwenty-io/boshapi/internal/auth"
	"github.com/fivetwenty-io/boshapi/internal/client"
	boshhttp "github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	retriesForTests = 3
	backoffLimit    = time.Second
)

// countingServer serves handler and counts the requests that reach it.
func countingServer(t *testing.T, handler func(http.ResponseWriter, *http.Request)) (*httptest.Server, *atomic.Int32) {
	t.Helper()

	var hits atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		hits.Add(1)
		handler(writer, req)
	}))
	t.Cleanup(server.Close)

	return server, &hits
}

// answerWith returns a handler that always answers with status.
func answerWith(status int) func(http.ResponseWriter, *http.Request) {
	return func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(status)
	}
}

// fastRetries returns a client that retries up to retriesForTests times
// with a 1ms backoff.
func fastRetries(baseURL string, opts ...boshhttp.Option) *boshhttp.Client {
	opts = append(opts, boshhttp.WithRetryConfig(retriesForTests, time.Millisecond, time.Millisecond))

	return boshhttp.NewClient(baseURL, nil, opts...)
}

// closedAddress returns a loopback address that nothing listens on.
func closedAddress(t *testing.T) string {
	t.Helper()

	var listenConfig net.ListenConfig

	listener, err := listenConfig.Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	addr := listener.Addr().String()
	require.NoError(t, listener.Close())

	return addr
}

func TestGetRetriesOn503(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	server, hits := countingServer(t, func(writer http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) < 3 {
			writer.WriteHeader(http.StatusServiceUnavailable)

			return
		}

		writeString(t, writer, `{}`)
	})

	resp, err := fastRetries(server.URL).Get(context.Background(), "/info", nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.EqualValues(t, 3, hits.Load())
}

func TestGetIsNotResentAfterA500(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, answerWith(http.StatusInternalServerError))

	_, err := fastRetries(server.URL).Get(context.Background(), "/info", nil)
	require.Error(t, err)
	assert.EqualValues(t, 1, hits.Load())
}

func TestPostIsNotResentAfterA503(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, answerWith(http.StatusServiceUnavailable))

	_, err := fastRetries(server.URL).PostYAML(context.Background(), "/deployments", "name: cf", nil)
	require.Error(t, err)

	var apiErr *boshapi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusServiceUnavailable, apiErr.StatusCode)
	assert.False(t, boshapi.IsOutcomeUnknown(err), "a 503 means the director turned the request away")
	assert.EqualValues(t, 1, hits.Load())
}

func TestPostIsNotResentWhenTheConnectionDropsAfterSend(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, func(writer http.ResponseWriter, req *http.Request) {
		_, err := io.ReadAll(req.Body)
		assert.NoError(t, err)

		hijacker, ok := writer.(http.Hijacker)
		if !assert.True(t, ok, "the test server cannot hijack connections") {
			return
		}

		conn, _, err := hijacker.Hijack()
		if !assert.NoError(t, err) {
			return
		}

		assert.NoError(t, conn.Close())
	})

	_, err := fastRetries(server.URL).
		PostYAML(boshapi.WithContextID(context.Background(), "ctx-1"), "/deployments", "name: cf", nil)
	require.Error(t, err)

	assert.True(t, boshapi.IsOutcomeUnknown(err), "got %v", err)
	assert.EqualValues(t, 1, hits.Load())

	var transportErr *boshapi.TransportError
	require.ErrorAs(t, err, &transportErr)
	assert.Equal(t, http.MethodPost, transportErr.Method)
	assert.Equal(t, "/deployments", transportErr.Path)
	assert.Equal(t, "ctx-1", transportErr.ContextID)
	assert.True(t, transportErr.Sent)
	assert.True(t, transportErr.Mutation)
	assert.False(t, transportErr.Timeout)
	assert.Equal(t, 1, transportErr.Attempts)
	assert.Contains(t, err.Error(), "ctx-1")
	assert.Contains(t, err.Error(), "may have accepted")
}

func assertGatewayAnswerIsOutcomeUnknown(t *testing.T, status int) {
	t.Helper()

	server, hits := countingServer(t, answerWith(status))

	_, err := fastRetries(server.URL).Post(context.Background(), "/deployments/cf/errands/smoke/runs", map[string]any{})
	require.Error(t, err)

	var apiErr *boshapi.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, status, apiErr.StatusCode)
	assert.True(t, apiErr.Mutation)
	assert.True(t, boshapi.IsOutcomeUnknown(err), "got %v", err)
	assert.EqualValues(t, 1, hits.Load())
}

func TestPost502IsOutcomeUnknown(t *testing.T) {
	t.Parallel()

	assertGatewayAnswerIsOutcomeUnknown(t, http.StatusBadGateway)
}

func TestPost504IsOutcomeUnknown(t *testing.T) {
	t.Parallel()

	assertGatewayAnswerIsOutcomeUnknown(t, http.StatusGatewayTimeout)
}

func TestGet502IsNotOutcomeUnknown(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, answerWith(http.StatusBadGateway))

	_, err := fastRetries(server.URL).Get(context.Background(), "/deployments", nil)
	require.Error(t, err)
	assert.False(t, boshapi.IsOutcomeUnknown(err))
	assert.EqualValues(t, retriesForTests+1, hits.Load())
}

func TestTaskCreatingGetIsNotResentAfterA503(t *testing.T) {
	t.Parallel()

	calls := map[string]func(context.Context, *client.Client) error{
		"VMs().ListDetailed": func(ctx context.Context, director *client.Client) error {
			_, err := director.VMs().ListDetailed(ctx, "cf")

			return fmt.Errorf("VMs().ListDetailed: %w", err)
		},
		"Instances().ListDetailed": func(ctx context.Context, director *client.Client) error {
			_, err := director.Instances().ListDetailed(ctx, "cf")

			return fmt.Errorf("Instances().ListDetailed: %w", err)
		},
		"Instances().FetchLogs": func(ctx context.Context, director *client.Client) error {
			_, err := director.Instances().FetchLogs(ctx, "cf", "web", "0", nil)

			return fmt.Errorf("Instances().FetchLogs: %w", err)
		},
	}

	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			for _, status := range []int{http.StatusServiceUnavailable, http.StatusBadGateway} {
				server, hits := countingServer(t, answerWith(status))

				director, err := client.New(context.Background(), &boshapi.Config{
					DirectorURL:  server.URL,
					RetryMax:     retriesForTests,
					RetryWaitMin: time.Millisecond,
					RetryWaitMax: time.Millisecond,
				})
				require.NoError(t, err)

				err = call(context.Background(), director)
				require.Error(t, err)
				assert.EqualValues(t, 1, hits.Load(), "status %d", status)
				assert.Equal(t, status == http.StatusBadGateway, boshapi.IsOutcomeUnknown(err),
					"status %d: %v", status, err)
			}
		})
	}
}

func TestPostIsRetriedWhenTheDialFails(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, func(writer http.ResponseWriter, _ *http.Request) {
		writeString(t, writer, `{}`)
	})

	closed := closedAddress(t)
	live := server.Listener.Addr().String()

	var dials atomic.Int32

	dialer := &net.Dialer{Timeout: time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			if dials.Add(1) == 1 {
				return dialer.DialContext(ctx, network, closed)
			}

			return dialer.DialContext(ctx, network, live)
		},
	}

	clients := &boshhttp.Clients{
		JSON:   &http.Client{Transport: transport},
		Stream: &http.Client{Transport: transport},
	}

	resp, err := fastRetries(server.URL, boshhttp.WithClients(clients)).
		PostYAML(context.Background(), "/deployments", "name: cf", nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.EqualValues(t, 2, dials.Load())
	assert.EqualValues(t, 1, hits.Load())
}

func TestPostThatNeverConnectsCountsItsAttempts(t *testing.T) {
	t.Parallel()

	_, err := fastRetries("http://"+closedAddress(t)).
		PostYAML(context.Background(), "/deployments", "name: cf", nil)
	require.Error(t, err)

	var transportErr *boshapi.TransportError
	require.ErrorAs(t, err, &transportErr)
	assert.False(t, transportErr.Sent)
	assert.Equal(t, retriesForTests+1, transportErr.Attempts)
	assert.False(t, boshapi.IsOutcomeUnknown(err), "a request that never connected was not sent")
	assert.Contains(t, err.Error(), "4 attempts")
	assert.Contains(t, err.Error(), "never reached the director")
}

// countingTokens hands out a fixed token and counts refreshes.
type countingTokens struct {
	refreshes atomic.Int32
}

func (c *countingTokens) GetToken(context.Context) (string, error) { return "token", nil }

func (c *countingTokens) RefreshToken(context.Context, string) (string, error) {
	c.refreshes.Add(1)

	return "token", nil
}

// resolver returns credentials that take their bearer tokens from c.
func (c *countingTokens) resolver() auth.Resolver {
	return auth.Fixed(auth.Credentials{Tokens: c})
}

func TestUnauthorizedRefreshesOnceForPost(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, answerWith(http.StatusUnauthorized))
	tokens := &countingTokens{}

	director := boshhttp.NewClient(server.URL, tokens.resolver(),
		boshhttp.WithRetryConfig(retriesForTests, time.Millisecond, time.Millisecond))

	_, err := director.PostYAML(context.Background(), "/deployments", "name: cf", nil)
	require.Error(t, err)
	assert.True(t, boshapi.IsUnauthorized(err), "got %v", err)
	assert.EqualValues(t, 1, tokens.refreshes.Load())
	assert.EqualValues(t, 2, hits.Load())
}

func TestRetryBackoffEndsWithTheContext(t *testing.T) {
	t.Parallel()

	server, _ := countingServer(t, answerWith(http.StatusServiceUnavailable))

	director := boshhttp.NewClient(server.URL, nil,
		boshhttp.WithRetryConfig(retriesForTests, 5*time.Second, 10*time.Second))

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := director.Get(ctx, "/info", nil)

	require.Error(t, err)
	assert.Less(t, time.Since(start), backoffLimit)
	require.ErrorIs(t, err, context.DeadlineExceeded)

	var transportErr *boshapi.TransportError
	require.ErrorAs(t, err, &transportErr)
	assert.Equal(t, 1, transportErr.Attempts, "the deadline passed during the first backoff")
	assert.False(t, transportErr.Timeout)
}

func TestBackoffCutShortReportsTheDirectorsLastAnswer(t *testing.T) {
	t.Parallel()

	server, _ := countingServer(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusServiceUnavailable)
		writeString(t, writer, `{"code":100,"description":"director is restarting"}`)
	})

	director := boshhttp.NewClient(server.URL, nil,
		boshhttp.WithRetryConfig(retriesForTests, 5*time.Second, 10*time.Second))

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	_, err := director.Get(ctx, "/info", nil)
	require.Error(t, err)

	var transportErr *boshapi.TransportError
	require.ErrorAs(t, err, &transportErr)
	require.ErrorIs(t, transportErr.ContextErr, context.DeadlineExceeded)
	require.NotNil(t, transportErr.LastAnswer)
	assert.Equal(t, http.StatusServiceUnavailable, transportErr.LastAnswer.StatusCode)
	assert.Equal(t, "director is restarting", transportErr.LastAnswer.Description)

	assert.Contains(t, err.Error(), server.URL+"/info", "the error names the director URL")
	assert.Contains(t, err.Error(), "The director last answered HTTP 503 (code 100): director is restarting.")
	assert.Contains(t, err.Error(), "The caller stopped waiting when its context deadline passed")
	assert.NotContains(t, err.Error(), "connection broke")
}

func TestCallerThatStopsWaitingIsNamedInTheError(t *testing.T) {
	t.Parallel()

	server := hungServer(t)

	clients, err := boshhttp.NewClients(&boshapi.Config{HTTPTimeout: time.Minute})
	require.NoError(t, err)

	director := boshhttp.NewClient(server.URL, nil, boshhttp.WithClients(clients))

	deadlineCtx, cancelDeadline := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancelDeadline()

	_, err = director.Get(deadlineCtx, "/deployments", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "The caller stopped waiting when its context deadline passed")
	assert.NotContains(t, err.Error(), "connection broke")

	cancelCtx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)

	_, err = director.Get(cancelCtx, "/deployments", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "The caller stopped waiting when its context was cancelled")
	assert.NotContains(t, err.Error(), "connection broke")

	var transportErr *boshapi.TransportError
	require.ErrorAs(t, err, &transportErr)
	assert.ErrorIs(t, transportErr.ContextErr, context.Canceled)
}

func TestCancelledPostStillSaysTheDirectorMayHaveAcceptedIt(t *testing.T) {
	t.Parallel()

	server := hungServer(t)

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)

	_, err := fastRetries(server.URL).PostYAML(ctx, "/deployments", "name: cf", nil)
	require.Error(t, err)
	assert.True(t, boshapi.IsOutcomeUnknown(err), "got %v", err)
	assert.Contains(t, err.Error(), "the director may have accepted it, and it was not resent")
	assert.NotContains(t, err.Error(), "stopped waiting")
}

func TestWithoutRetriesSendsAGetOnce(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, answerWith(http.StatusServiceUnavailable))

	_, err := fastRetries(server.URL).Get(boshapi.WithoutRetries(context.Background()), "/info", nil)
	require.Error(t, err)
	assert.EqualValues(t, 1, hits.Load())
}

// hungServer accepts requests and never answers them.
func hungServer(t *testing.T) *httptest.Server {
	t.Helper()

	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		<-release
	}))

	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })

	return server
}

func TestTimeoutIsReportedAsTransportTimeout(t *testing.T) {
	t.Parallel()

	server := hungServer(t)

	clients, err := boshhttp.NewClients(&boshapi.Config{HTTPTimeout: 200 * time.Millisecond})
	require.NoError(t, err)

	director := boshhttp.NewClient(server.URL, nil, boshhttp.WithClients(clients))

	_, err = director.Get(context.Background(), "/info", nil)
	require.Error(t, err)

	var transportErr *boshapi.TransportError
	require.ErrorAs(t, err, &transportErr)
	assert.True(t, transportErr.Timeout)
	assert.True(t, transportErr.Sent)
	assert.Equal(t, http.MethodGet, transportErr.Method)
	assert.Equal(t, "/info", transportErr.Path)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Contains(t, err.Error(), "did not answer in time")
}

func TestCallerDeadlineIsNotATransportTimeout(t *testing.T) {
	t.Parallel()

	server := hungServer(t)

	clients, err := boshhttp.NewClients(&boshapi.Config{HTTPTimeout: time.Minute})
	require.NoError(t, err)

	director := boshhttp.NewClient(server.URL, nil, boshhttp.WithClients(clients))

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	_, err = director.Get(ctx, "/info", nil)
	require.Error(t, err)

	var transportErr *boshapi.TransportError
	require.ErrorAs(t, err, &transportErr)
	assert.False(t, transportErr.Timeout, "the caller's deadline is not a transport timeout")
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

// dropsFirstRequestTo answers every request with 200 and {}, except the first
// request to path, which it reads in full and then answers by closing the
// connection. It counts the requests to path.
func dropsFirstRequestTo(t *testing.T, path string) (*httptest.Server, *atomic.Int32) {
	t.Helper()

	var hits atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		if req.URL.Path == path && hits.Add(1) == 1 {
			_, err := io.ReadAll(req.Body)
			assert.NoError(t, err)

			hijacker, ok := writer.(http.Hijacker)
			if !assert.True(t, ok, "the test server cannot hijack connections") {
				return
			}

			conn, _, err := hijacker.Hijack()
			if !assert.NoError(t, err) {
				return
			}

			assert.NoError(t, conn.Close())

			return
		}

		writeString(t, writer, `{}`)
	}))
	t.Cleanup(server.Close)

	return server, &hits
}

func TestTaskCreatingGetIsNotReplayedOnAReusedConnection(t *testing.T) {
	t.Parallel()

	const vmsPath = "/deployments/cf/vms"

	sharedClients := func(t *testing.T) boshhttp.Option {
		t.Helper()

		clients, err := boshhttp.NewClients(&boshapi.Config{HTTPTimeout: 5 * time.Second})
		require.NoError(t, err)

		return boshhttp.WithClients(clients)
	}

	cases := map[string]struct {
		build   func(t *testing.T, baseURL string) *boshhttp.Client
		noRetry bool
	}{
		"RetryMax 0 on the shared transport": {
			build: func(t *testing.T, baseURL string) *boshhttp.Client {
				t.Helper()

				return boshhttp.NewClient(baseURL, nil, sharedClients(t))
			},
		},
		"RetryMax 0 on the default transport": {
			build: func(_ *testing.T, baseURL string) *boshhttp.Client {
				return boshhttp.NewClient(baseURL, nil)
			},
		},
		"WithoutRetries on the shared transport": {
			build: func(t *testing.T, baseURL string) *boshhttp.Client {
				t.Helper()

				return fastRetries(baseURL, sharedClients(t))
			},
			noRetry: true,
		},
		"RetryMax 3 on the shared transport": {
			build: func(t *testing.T, baseURL string) *boshhttp.Client {
				t.Helper()

				return fastRetries(baseURL, sharedClients(t))
			},
		},
	}

	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			if testCase.noRetry {
				ctx = boshapi.WithoutRetries(ctx)
			}

			server, hits := dropsFirstRequestTo(t, vmsPath)
			director := testCase.build(t, server.URL)

			// An earlier request leaves an idle keep-alive connection behind.
			_, err := director.Get(ctx, "/info", nil)
			require.NoError(t, err)

			_, err = director.GetStartingTask(ctx, vmsPath, url.Values{"format": {"full"}})
			require.Error(t, err, "the dropped GET must not be replayed into a second task")
			assert.EqualValues(t, 1, hits.Load())
			assert.True(t, boshapi.IsOutcomeUnknown(err), "got %v", err)

			var transportErr *boshapi.TransportError
			require.ErrorAs(t, err, &transportErr)
			assert.True(t, transportErr.Sent)
			assert.True(t, transportErr.Mutation)
		})
	}
}

// resetsFirstRequest answers every request with 200 and {}, except the first,
// which it reads and then answers by resetting the connection.
func resetsFirstRequest(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()

	return countingServer(t, func() func(http.ResponseWriter, *http.Request) {
		var calls atomic.Int32

		return func(writer http.ResponseWriter, _ *http.Request) {
			if calls.Add(1) > 1 {
				writeString(t, writer, `{}`)

				return
			}

			hijacker, isHijacker := writer.(http.Hijacker)
			if !assert.True(t, isHijacker, "the test server cannot hijack connections") {
				return
			}

			conn, _, err := hijacker.Hijack()
			if !assert.NoError(t, err) {
				return
			}

			tcpConn, isTCP := conn.(*net.TCPConn)
			if assert.True(t, isTCP, "the hijacked connection is not TCP") {
				// A zero linger turns the close into a reset.
				assert.NoError(t, tcpConn.SetLinger(0))
			}

			assert.NoError(t, conn.Close())
		}
	}())
}

func TestGetIsRetriedAfterAConnectionReset(t *testing.T) {
	t.Parallel()

	server, hits := resetsFirstRequest(t)

	resp, err := fastRetries(server.URL).Get(context.Background(), "/deployments", nil)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.EqualValues(t, 2, hits.Load())
}

func TestPostIsNotResentAfterATimeoutThatFiresAfterSend(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	server, hits := countingServer(t, func(http.ResponseWriter, *http.Request) {
		<-release
	})
	t.Cleanup(func() { close(release) })

	clients, err := boshhttp.NewClients(&boshapi.Config{HTTPTimeout: 200 * time.Millisecond})
	require.NoError(t, err)

	_, err = fastRetries(server.URL, boshhttp.WithClients(clients)).
		PostYAML(context.Background(), "/deployments", "name: cf", nil)
	require.Error(t, err)
	assert.EqualValues(t, 1, hits.Load())
	assert.True(t, boshapi.IsOutcomeUnknown(err), "got %v", err)

	var transportErr *boshapi.TransportError
	require.ErrorAs(t, err, &transportErr)
	assert.True(t, transportErr.Timeout)
	assert.True(t, transportErr.Sent)
	assert.Equal(t, 1, transportErr.Attempts)
}

func TestRetryAfterIsCappedAtRetryWaitMax(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	server, hits := countingServer(t, func(writer http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			writer.Header().Set("Retry-After", "3600")
			writer.WriteHeader(http.StatusServiceUnavailable)

			return
		}

		writeString(t, writer, `{}`)
	})

	director := boshhttp.NewClient(server.URL, nil,
		boshhttp.WithRetryConfig(retriesForTests, time.Millisecond, 10*time.Millisecond))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	start := time.Now()
	resp, err := director.Get(ctx, "/info", nil)
	require.NoError(t, err, "a Retry-After of an hour must wait no longer than RetryWaitMax")
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Less(t, time.Since(start), backoffLimit)
	assert.EqualValues(t, 2, hits.Load())
}

func TestHandBuiltClientsDoNotFollowRedirects(t *testing.T) {
	t.Parallel()

	var elsewhere atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/elsewhere" {
			elsewhere.Add(1)
			writeString(t, writer, `{}`)

			return
		}

		http.Redirect(writer, req, "/elsewhere", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(server.Close)

	transport := &http.Transport{}
	t.Cleanup(transport.CloseIdleConnections)

	clients := &boshhttp.Clients{
		JSON:   &http.Client{Transport: transport},
		Stream: &http.Client{Transport: transport},
	}
	director := boshhttp.NewClient(server.URL, nil, boshhttp.WithClients(clients))

	_, err := director.PostYAML(context.Background(), "/deployments", "name: cf", nil)

	var redirectErr *boshapi.RedirectError
	require.ErrorAs(t, err, &redirectErr)
	assert.Equal(t, http.StatusTemporaryRedirect, redirectErr.Status)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL+"/resources/abc", nil)
	require.NoError(t, err)

	streamResp, err := director.StreamClient().Do(req)
	require.NoError(t, err)
	require.NoError(t, streamResp.Body.Close())
	assert.Equal(t, http.StatusTemporaryRedirect, streamResp.StatusCode)

	assert.EqualValues(t, 0, elsewhere.Load(), "a redirect was followed")
}

// roundTripperFunc adapts a function to http.RoundTripper.
type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestTaskCreatingGetRefusesATransportThatKeepsConnections(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, func(writer http.ResponseWriter, _ *http.Request) {
		writeString(t, writer, `{}`)
	})

	plain := &http.Transport{}
	t.Cleanup(plain.CloseIdleConnections)

	custom := roundTripperFunc(plain.RoundTrip)
	clients := &boshhttp.Clients{
		JSON:   &http.Client{Transport: custom},
		Stream: &http.Client{Transport: custom},
	}
	director := boshhttp.NewClient(server.URL, nil, boshhttp.WithClients(clients))

	_, err := director.Get(context.Background(), "/info", nil)
	require.NoError(t, err, "a plain GET goes through any transport")

	_, err = director.GetStartingTask(context.Background(), "/deployments/cf/vms", nil)
	require.ErrorIs(t, err, boshhttp.ErrTransportReusesConnections)
	assert.False(t, boshapi.IsOutcomeUnknown(err), "the GET was never sent")
	assert.EqualValues(t, 1, hits.Load())
}

func TestTimeoutWhileReadingTheBodyIsReportedAsTransportTimeout(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Length", "100")
		writer.WriteHeader(http.StatusOK)
		writeString(t, writer, `{"partial":`)

		flusher, isFlusher := writer.(http.Flusher)
		if assert.True(t, isFlusher, "the test server cannot flush") {
			flusher.Flush()
		}

		<-release
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })

	clients, err := boshhttp.NewClients(&boshapi.Config{HTTPTimeout: 200 * time.Millisecond})
	require.NoError(t, err)

	director := boshhttp.NewClient(server.URL, nil, boshhttp.WithClients(clients))

	_, err = director.Get(context.Background(), "/deployments", nil)
	require.Error(t, err)

	var transportErr *boshapi.TransportError
	require.ErrorAs(t, err, &transportErr)
	assert.True(t, transportErr.Timeout, "got %v", err)
	assert.True(t, transportErr.Sent)
	assert.Contains(t, err.Error(), "did not answer in time")
	assert.NotContains(t, err.Error(), "connection broke")
}

func TestWithClientsKeepsTheDefaultClientWhenGivenNone(t *testing.T) {
	t.Parallel()

	var elsewhere atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/elsewhere":
			elsewhere.Add(1)
			writeString(t, writer, `{}`)
		case "/redirect":
			http.Redirect(writer, req, "/elsewhere", http.StatusTemporaryRedirect)
		default:
			writeString(t, writer, `{}`)
		}
	}))
	t.Cleanup(server.Close)

	for name, clients := range map[string]*boshhttp.Clients{"nil Clients": nil, "empty Clients": {}} {
		director := boshhttp.NewClient(server.URL, nil, boshhttp.WithClients(clients))

		_, err := director.Get(context.Background(), "/info", nil)
		require.NoError(t, err, name)

		_, err = director.GetStartingTask(context.Background(), "/deployments/cf/vms", nil)
		require.NoError(t, err, name)

		_, err = director.PostYAML(context.Background(), "/redirect", "name: cf", nil)

		var redirectErr *boshapi.RedirectError
		require.ErrorAs(t, err, &redirectErr, name)
		assert.Equal(t, http.StatusTemporaryRedirect, redirectErr.Status, name)
	}

	assert.EqualValues(t, 0, elsewhere.Load(), "a redirect was followed")
}
