package http_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fivetwenty-io/boshapi/internal/auth"
	boshhttp "github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// rejectedToken is the token the director answers 401 to.
const rejectedToken = "gen-1"

// rotatingTokens hands out its current token and records the stale token
// each refresh is given.
type rotatingTokens struct {
	mu      sync.Mutex
	current string
	next    string
	stales  []string
	err     error
}

func (r *rotatingTokens) GetToken(context.Context) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.current, nil
}

func (r *rotatingTokens) RefreshToken(_ context.Context, stale string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.stales = append(r.stales, stale)
	if r.err != nil {
		return "", r.err
	}

	r.current = r.next

	return r.current, nil
}

func (r *rotatingTokens) set(token string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.current = token
}

func (r *rotatingTokens) seenStales() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]string(nil), r.stales...)
}

func TestA401RefreshIsGivenTheTokenTheRequestCarried(t *testing.T) {
	t.Parallel()

	tokens := &rotatingTokens{current: rejectedToken, next: "gen-3"}

	var (
		lock   sync.Mutex
		bearer []string
	)

	server, _ := countingServer(t, func(writer http.ResponseWriter, req *http.Request) {
		lock.Lock()
		bearer = append(bearer, req.Header.Get("Authorization"))
		lock.Unlock()

		if req.Header.Get("Authorization") == "Bearer "+rejectedToken {
			// Another request replaced the cached token while this one
			// was on its way, so the cache no longer holds gen-1.
			tokens.set("gen-2")
			writer.WriteHeader(http.StatusUnauthorized)

			return
		}

		writer.WriteHeader(http.StatusOK)
	})

	director := boshhttp.NewClient(server.URL, auth.Fixed(auth.Credentials{Tokens: tokens}))

	_, err := director.Get(context.Background(), "/deployments", nil)
	require.NoError(t, err)

	assert.Equal(t, []string{rejectedToken}, tokens.seenStales(), "the refresh names the token the director rejected")

	lock.Lock()
	defer lock.Unlock()

	assert.Equal(t, []string{"Bearer gen-1", "Bearer gen-3"}, bearer)
}

// unauthorizedThen answers 401 to the first request and status to the rest.
func unauthorizedThen(status int) func(http.ResponseWriter, *http.Request) {
	var first atomic.Bool

	return func(writer http.ResponseWriter, _ *http.Request) {
		if first.CompareAndSwap(false, true) {
			writer.WriteHeader(http.StatusUnauthorized)

			return
		}

		writer.WriteHeader(status)
	}
}

func TestA401ResendKeepsWithoutRetries(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, unauthorizedThen(http.StatusServiceUnavailable))
	director := boshhttp.NewClient(server.URL, (&countingTokens{}).resolver(),
		boshhttp.WithRetryConfig(retriesForTests, time.Millisecond, time.Millisecond))

	_, err := director.Get(boshapi.WithoutRetries(context.Background()), "/deployments", nil)
	require.Error(t, err)
	assert.EqualValues(t, 2, hits.Load(), "the 401 and one resend, which is not retried")
}

func TestA401ResendKeepsTheTaskCreatingMark(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, unauthorizedThen(http.StatusServiceUnavailable))
	director := boshhttp.NewClient(server.URL, (&countingTokens{}).resolver(),
		boshhttp.WithRetryConfig(retriesForTests, time.Millisecond, time.Millisecond))

	_, err := director.GetStartingTask(context.Background(), "/deployments/cf/vms", nil)
	require.Error(t, err)
	assert.EqualValues(t, 2, hits.Load(), "the resend still follows the mutation rule")
}

func TestA401WithBasicAuthIsNotResent(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, answerWith(http.StatusUnauthorized))
	director := boshhttp.NewClient(server.URL, auth.Fixed(auth.Credentials{Username: "admin", Password: "password"}))

	_, err := director.Get(context.Background(), "/deployments", nil)
	require.Error(t, err)
	assert.True(t, boshapi.IsUnauthorized(err))
	assert.EqualValues(t, 1, hits.Load(), "nothing can be refreshed for HTTP Basic")
}

var errUAADown = errors.New("uaa is down")

func TestFailedRefreshReportsThe401AndItsCause(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, answerWith(http.StatusUnauthorized))
	tokens := &rotatingTokens{current: rejectedToken, err: errUAADown}
	director := boshhttp.NewClient(server.URL, auth.Fixed(auth.Credentials{Tokens: tokens}))

	_, err := director.Post(context.Background(), "/deployments", nil)
	require.Error(t, err)
	assert.True(t, boshapi.IsUnauthorized(err), "got %v", err)
	require.ErrorIs(t, err, errUAADown)
	assert.Contains(t, err.Error(), "HTTP 401")
	assert.Contains(t, err.Error(), "refresh")
	assert.EqualValues(t, 1, hits.Load())
}

func TestStaticTokenRejectedReportsItCannotRefresh(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, answerWith(http.StatusUnauthorized))
	director := boshhttp.NewClient(server.URL, auth.Fixed(auth.Credentials{Tokens: auth.StaticToken("old")}))

	_, err := director.Get(context.Background(), "/deployments", nil)
	require.ErrorIs(t, err, boshapi.ErrStaticTokenCannotRefresh)
	assert.True(t, boshapi.IsUnauthorized(err))
	assert.EqualValues(t, 1, hits.Load())
}

func TestUnauthenticatedRequestNeverResolvesCredentials(t *testing.T) {
	t.Parallel()

	var resolved atomic.Int32

	server, _ := countingServer(t, func(writer http.ResponseWriter, req *http.Request) {
		assert.Empty(t, req.Header.Get("Authorization"))
		writer.WriteHeader(http.StatusOK)
	})

	director := boshhttp.NewClient(server.URL, func(context.Context) (*auth.Credentials, error) {
		resolved.Add(1)

		return &auth.Credentials{Tokens: auth.StaticToken("token")}, nil
	})

	_, err := director.Do(context.Background(), &boshhttp.Request{Method: http.MethodGet, Path: "/info", NoAuth: true})
	require.NoError(t, err)
	assert.Zero(t, resolved.Load())
}

var errNoCredentials = errors.New("no credentials")

func TestCredentialFailureSendsNothing(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, answerWith(http.StatusOK))
	director := boshhttp.NewClient(server.URL, func(context.Context) (*auth.Credentials, error) {
		return nil, errNoCredentials
	})

	_, err := director.Post(context.Background(), "/deployments", nil)
	require.ErrorIs(t, err, errNoCredentials)
	assert.Contains(t, err.Error(), "POST /deployments was not sent")
	assert.False(t, boshapi.IsOutcomeUnknown(err))
	assert.Zero(t, hits.Load())
}

// tokenClient returns the token client over server's transport, with
// retriesForTests retries and a 1ms backoff.
func tokenClient(t *testing.T) *http.Client {
	t.Helper()

	clients, err := boshhttp.NewClients(&boshapi.Config{HTTPTimeout: 5 * time.Second})
	require.NoError(t, err)

	return boshhttp.NewTokenClient(clients, retriesForTests, time.Millisecond, time.Millisecond)
}

// postToken posts a token request to url under ctx and returns the status.
func postToken(t *testing.T, ctx context.Context, client *http.Client, url string) int {
	t.Helper()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	require.NoError(t, err)

	resp, err := client.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	return resp.StatusCode
}

func TestTokenRequestIsRetriedOn5xx(t *testing.T) {
	t.Parallel()

	var answered atomic.Int32

	server, hits := countingServer(t, func(writer http.ResponseWriter, _ *http.Request) {
		if answered.Add(1) < 3 {
			writer.WriteHeader(http.StatusBadGateway)

			return
		}

		writer.WriteHeader(http.StatusOK)
	})

	status := postToken(t, context.Background(), tokenClient(t), server.URL+"/oauth/token")
	assert.Equal(t, http.StatusOK, status)
	assert.EqualValues(t, 3, hits.Load(), "a token grant has no side effects, so a 5xx is retried")
}

func TestTokenRequestIsNotRetriedOn4xx(t *testing.T) {
	t.Parallel()

	for _, status := range []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusTooManyRequests} {
		server, hits := countingServer(t, answerWith(status))

		got := postToken(t, context.Background(), tokenClient(t), server.URL+"/oauth/token")
		assert.Equal(t, status, got)
		assert.EqualValues(t, 1, hits.Load(), "HTTP %d", status)
	}
}

func TestTokenRequestGivesBackTheLast5xx(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, answerWith(http.StatusServiceUnavailable))

	status := postToken(t, context.Background(), tokenClient(t), server.URL+"/oauth/token")
	assert.Equal(t, http.StatusServiceUnavailable, status)
	assert.EqualValues(t, retriesForTests+1, hits.Load())
}

func TestTokenRequestIsRetriedWhenTheDialFails(t *testing.T) {
	t.Parallel()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "http://"+closedAddress(t)+"/oauth/token", nil)
	require.NoError(t, err)

	start := time.Now()
	resp, err := tokenClient(t).Do(req)

	if resp != nil {
		require.NoError(t, resp.Body.Close())
	}

	require.Error(t, err)
	assert.Less(t, time.Since(start), backoffLimit)
}

func TestTokenRequestHonoursWithoutRetries(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, answerWith(http.StatusServiceUnavailable))

	status := postToken(t, boshapi.WithoutRetries(context.Background()), tokenClient(t), server.URL+"/oauth/token")
	assert.Equal(t, http.StatusServiceUnavailable, status)
	assert.EqualValues(t, 1, hits.Load())
}

func TestTokenRequestNeverFollowsARedirect(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, func(writer http.ResponseWriter, req *http.Request) {
		http.Redirect(writer, req, "/elsewhere", http.StatusFound)
	})

	status := postToken(t, context.Background(), tokenClient(t), server.URL+"/oauth/token")
	assert.Equal(t, http.StatusFound, status)
	assert.EqualValues(t, 1, hits.Load())
}

// requireFreshTokenRejected checks that err keeps its *boshapi.APIError and
// explains a 401 that a freshly issued token drew.
func requireFreshTokenRejected(t *testing.T, err error) {
	t.Helper()

	require.Error(t, err)

	var apiErr *boshapi.APIError

	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusUnauthorized, apiErr.StatusCode)
	assert.True(t, boshapi.IsUnauthorized(err), "got %v", err)

	msg := err.Error()
	assert.Contains(t, msg, "HTTP 401")
	assert.Contains(t, msg, "freshly issued token")
	assert.Contains(t, msg, "authority")
	assert.Contains(t, msg, "no scope")
	assert.Contains(t, msg, "different UAA")
}

func TestASecond401AfterAFreshTokenExplainsWhy(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, answerWith(http.StatusUnauthorized))
	tokens := &rotatingTokens{current: rejectedToken, next: "gen-2"}
	director := boshhttp.NewClient(server.URL, auth.Fixed(auth.Credentials{Tokens: tokens}))

	_, err := director.Get(context.Background(), "/deployments", nil)

	requireFreshTokenRejected(t, err)
	assert.EqualValues(t, 2, hits.Load(), "the 401 and one resend")
}

func TestASecond401AfterAFreshTokenExplainsWhyForADownload(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, answerWith(http.StatusUnauthorized))
	tokens := &rotatingTokens{current: rejectedToken, next: "gen-2"}
	director := boshhttp.NewClient(server.URL, auth.Fixed(auth.Credentials{Tokens: tokens}))

	body, err := director.GetStream(context.Background(), "/resources/abc", nil)

	require.Nil(t, body)
	requireFreshTokenRejected(t, err)
	assert.EqualValues(t, 2, hits.Load(), "the 401 and one resend")
}

func TestAFirst401OnlyReportsTheRejection(t *testing.T) {
	t.Parallel()

	server, _ := countingServer(t, answerWith(http.StatusUnauthorized))
	director := boshhttp.NewClient(server.URL, auth.Fixed(auth.Credentials{Username: "admin", Password: "password"}))

	_, err := director.Get(context.Background(), "/deployments", nil)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "freshly issued token", "no token was issued, so none was refused")
}

func TestAFailedRefreshGivesNoFreshTokenHint(t *testing.T) {
	t.Parallel()

	for name, call := range map[string]func(*boshhttp.Client) error{
		"request": func(director *boshhttp.Client) error {
			_, err := director.Get(context.Background(), "/deployments", nil)

			return err
		},
		"download": func(director *boshhttp.Client) error {
			body, err := director.GetStream(context.Background(), "/resources/abc", nil)
			assert.Nil(t, body)

			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server, hits := countingServer(t, answerWith(http.StatusUnauthorized))
			tokens := &rotatingTokens{current: rejectedToken, err: errUAADown}
			director := boshhttp.NewClient(server.URL, auth.Fixed(auth.Credentials{Tokens: tokens}))

			err := call(director)

			require.ErrorIs(t, err, errUAADown)
			assert.True(t, boshapi.IsUnauthorized(err), "the 401 stays in the chain, got %v", err)
			assert.Contains(t, err.Error(), "refreshing the token failed")
			assert.NotContains(t, err.Error(), "freshly issued token", "no token was issued, so none was refused")
			assert.EqualValues(t, 1, hits.Load(), "the request was not resent")
		})
	}
}

// scopeDenied is the director's answer to a valid token that lacks the
// scope a route needs: a 401 with code 600000, UnauthorizedToAccessDeployment.
const scopeDenied = `{"code":600000,"description":"Not authorized to access deployment"}`

// TestAScopeDenialIsNotAnsweredWithANewToken checks every call that refreshes
// the token after a 401. A token that the director accepted but found short
// of a scope is valid, and a new token for the same client carries the same
// scopes, so neither a refresh nor a resend can help.
func TestAScopeDenialIsNotAnsweredWithANewToken(t *testing.T) {
	t.Parallel()

	calls := map[string]func(*boshhttp.Client) error{
		"JSON request": func(director *boshhttp.Client) error {
			_, err := director.Get(context.Background(), "/deployments/cf", nil)

			return err
		},
		"download": func(director *boshhttp.Client) error {
			body, err := director.GetStream(context.Background(), "/resources/blob", nil)
			if body != nil {
				_ = body.Close()
			}

			return err
		},
		"upload": func(director *boshhttp.Client) error {
			_, err := director.PostStream(context.Background(), "/releases", nil, "application/x-compressed",
				strings.NewReader("tarball"), int64(len("tarball")))

			return err
		},
	}

	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server, hits := countingServer(t, func(writer http.ResponseWriter, req *http.Request) {
				_, _ = io.Copy(io.Discard, req.Body)

				writer.WriteHeader(http.StatusUnauthorized)
				_, _ = io.WriteString(writer, scopeDenied)
			})
			tokens := &rotatingTokens{current: rejectedToken, next: "gen-2"}

			err := call(boshhttp.NewClient(server.URL, auth.Fixed(auth.Credentials{Tokens: tokens})))
			require.Error(t, err)
			assert.True(t, boshapi.IsForbidden(err))
			assert.False(t, boshapi.IsUnauthorized(err))
			assert.EqualValues(t, 1, hits.Load(), "a scope denial was sent again")
			assert.Empty(t, tokens.seenStales(), "a scope denial replaced a valid token")
		})
	}
}
