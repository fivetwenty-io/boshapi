package auth_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fivetwenty-io/boshapi/internal/auth"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testDirector = "https://director.example:25555"
	testClientID = "director-client"
	testSecret   = "s3cr3t-never-shown"
	// waitLimit bounds how long a caller whose context ended may take to
	// return.
	waitLimit = time.Second
	// callers is how many goroutines race for one token.
	callers = 20
	// hangLimit bounds how long a fake UAA holds a request.
	hangLimit = 5 * time.Second
)

// fakeUAA is a UAA token endpoint that issues gen-1, gen-2, and so on, and
// counts the requests it answers.
type fakeUAA struct {
	server *httptest.Server
	hits   atomic.Int32
	// expiresIn returns expires_in for the nth token, counting from 1.
	expiresIn func(n int32) int
	// before runs before the nth token is issued. It may block.
	before func(n int32, req *http.Request)
}

func newFakeUAA(t *testing.T) *fakeUAA {
	t.Helper()

	uaa := &fakeUAA{expiresIn: func(int32) int { return 3600 }}
	uaa.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		issued := uaa.hits.Add(1)

		if uaa.before != nil {
			uaa.before(issued, req)
		}

		writer.Header().Set("Content-Type", "application/json")
		_, err := fmt.Fprintf(writer, `{"access_token":"gen-%d","token_type":"bearer","expires_in":%d}`, issued, uaa.expiresIn(issued))
		assert.NoError(t, err)
	}))
	t.Cleanup(uaa.server.Close)

	return uaa
}

func (u *fakeUAA) tokenURL() string {
	return u.server.URL + "/oauth/token"
}

func (u *fakeUAA) manager() *auth.OAuth2TokenManager {
	return auth.NewOAuth2TokenManager(auth.OAuth2Config{
		Director:     testDirector,
		TokenURL:     u.tokenURL(),
		ClientID:     testClientID,
		ClientSecret: testSecret,
		HTTPClient:   u.server.Client(),
	})
}

func TestClientCredentialsGrantSendsNoScope(t *testing.T) {
	t.Parallel()

	uaa := newFakeUAA(t)
	uaa.before = func(_ int32, req *http.Request) {
		assert.Equal(t, http.MethodPost, req.Method)
		assert.Equal(t, "/oauth/token", req.URL.Path)
		assert.Equal(t, "application/x-www-form-urlencoded", req.Header.Get("Content-Type"))
		assert.Equal(t, "application/json", req.Header.Get("Accept"))

		user, pass, ok := req.BasicAuth()
		assert.True(t, ok, "client credentials go in HTTP Basic")
		assert.Equal(t, testClientID, user)
		assert.Equal(t, testSecret, pass)

		err := req.ParseForm()
		if err != nil {
			t.Errorf("parsing the token request form: %v", err)
		}

		assert.Equal(t, "client_credentials", req.PostForm.Get("grant_type"))
		assert.NotContains(t, req.PostForm, "scope", "UAA grants the client's own authorities")
		assert.Len(t, req.PostForm, 1, "the form carries the grant type only")
	}

	token, err := uaa.manager().GetToken(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "gen-1", token)
}

func TestValidTokenIsReused(t *testing.T) {
	t.Parallel()

	uaa := newFakeUAA(t)
	manager := uaa.manager()

	for range 3 {
		token, err := manager.GetToken(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "gen-1", token)
	}

	assert.EqualValues(t, 1, uaa.hits.Load())
}

func TestTokenRefreshIsSingleFlight(t *testing.T) {
	t.Parallel()

	uaa := newFakeUAA(t)
	// The first token is inside the 30-second margin, so it is expired as
	// soon as it arrives. The refresh answers slowly, so the callers pile up.
	uaa.expiresIn = func(n int32) int {
		if n == 1 {
			return 1
		}

		return 3600
	}
	uaa.before = func(n int32, _ *http.Request) {
		if n > 1 {
			time.Sleep(50 * time.Millisecond)
		}
	}

	manager := uaa.manager()

	expired, err := manager.GetToken(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "gen-1", expired)

	tokens := raceForTokens(t, func() (string, error) { return manager.GetToken(context.Background()) })

	for _, token := range tokens {
		assert.Equal(t, "gen-2", token)
	}

	assert.EqualValues(t, 2, uaa.hits.Load(), "one token request replaced the expired token for all callers")
}

// raceForTokens starts callers goroutines together, each calling get, and
// returns what they got.
func raceForTokens(t *testing.T, get func() (string, error)) []string {
	t.Helper()

	var (
		start  = make(chan struct{})
		group  sync.WaitGroup
		tokens = make([]string, callers)
		errs   = make([]error, callers)
	)

	for caller := range callers {
		group.Go(func() {
			<-start

			tokens[caller], errs[caller] = get()
		})
	}

	close(start)
	group.Wait()

	for caller, err := range errs {
		require.NoError(t, err, "caller %d", caller)
	}

	return tokens
}

func TestRefreshReplacesTheStaleTokenOnce(t *testing.T) {
	t.Parallel()

	uaa := newFakeUAA(t)
	manager := uaa.manager()

	first, err := manager.GetToken(context.Background())
	require.NoError(t, err)

	// gen-1 has not expired, but the director rejected it, so it is
	// replaced.
	second, err := manager.RefreshToken(context.Background(), first)
	require.NoError(t, err)
	assert.Equal(t, "gen-2", second)

	// A caller that also carried gen-1 finds it replaced already.
	again, err := manager.RefreshToken(context.Background(), first)
	require.NoError(t, err)
	assert.Equal(t, "gen-2", again)

	// An expiry-driven refresh leaves a valid token alone.
	current, err := manager.RefreshToken(context.Background(), "")
	require.NoError(t, err)
	assert.Equal(t, "gen-2", current)

	assert.EqualValues(t, 2, uaa.hits.Load())
}

func TestConcurrentRefreshesOfOneStaleTokenFetchOnce(t *testing.T) {
	t.Parallel()

	uaa := newFakeUAA(t)
	manager := uaa.manager()

	stale, err := manager.GetToken(context.Background())
	require.NoError(t, err)

	tokens := raceForTokens(t, func() (string, error) { return manager.RefreshToken(context.Background(), stale) })

	for _, token := range tokens {
		assert.Equal(t, "gen-2", token)
	}

	assert.EqualValues(t, 2, uaa.hits.Load())
}

func TestWaiterLeavesWhenItsContextEnds(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	uaa := newFakeUAA(t)
	uaa.before = func(n int32, _ *http.Request) {
		if n == 1 {
			select {
			case <-release:
			case <-time.After(hangLimit):
				t.Error("the test never released the winner's token request")
			}
		}
	}
	t.Cleanup(func() { close(release) })

	manager := uaa.manager()

	winner := make(chan error, 1)

	go func() {
		_, err := manager.GetToken(context.Background())
		winner <- err
	}()

	require.Eventually(t, func() bool { return uaa.hits.Load() == 1 }, waitLimit, time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := manager.GetToken(ctx)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(start), waitLimit)

	var authErr *boshapi.AuthError
	require.ErrorAs(t, err, &authErr)
	assert.Equal(t, boshapi.AuthStageToken, authErr.Stage)
	assert.Contains(t, err.Error(), "context ended")
	assert.EqualValues(t, 1, uaa.hits.Load(), "the waiter sent no token request")

	select {
	case err := <-winner:
		t.Fatalf("the winner returned before UAA answered: %v", err)
	default:
	}
}

// doneWatcher is a context that closes watched when Done is first called.
type doneWatcher struct {
	context.Context //nolint:containedctx // the type is itself a context

	once    sync.Once
	watched chan struct{}
}

func (w *doneWatcher) Done() <-chan struct{} {
	w.once.Do(func() { close(w.watched) })

	return w.Context.Done()
}

func TestWinnersContextEndingDoesNotFailTheWaiters(t *testing.T) {
	t.Parallel()

	uaa := newFakeUAA(t)
	uaa.before = func(n int32, req *http.Request) {
		if n == 1 {
			// The server notices the client leaving only once it has read
			// the request body.
			_, err := io.Copy(io.Discard, req.Body)
			if err != nil {
				t.Errorf("reading the token request body: %v", err)
			}

			select {
			case <-req.Context().Done():
			case <-time.After(hangLimit):
				t.Error("the winner's token request was never cancelled")
			}
		}
	}

	manager := uaa.manager()

	winnerCtx, cancelWinner := context.WithCancel(context.Background())
	defer cancelWinner()

	winner := make(chan error, 1)

	go func() {
		_, err := manager.GetToken(winnerCtx)
		winner <- err
	}()

	require.Eventually(t, func() bool { return uaa.hits.Load() == 1 }, waitLimit, time.Millisecond)

	type result struct {
		token string
		err   error
	}

	waiter := make(chan result, 1)
	waiterCtx := &doneWatcher{Context: context.Background(), watched: make(chan struct{})}

	go func() {
		token, err := manager.GetToken(waiterCtx)
		waiter <- result{token, err}
	}()

	// The waiter reads Done when it starts to wait for the winner's slot, so
	// from here on the winner's failure is one it was waiting on.
	<-waiterCtx.watched
	cancelWinner()

	require.ErrorIs(t, <-winner, context.Canceled)

	got := <-waiter
	require.NoError(t, got.err, "the waiter fetches its own token rather than taking the winner's error")
	assert.Equal(t, "gen-2", got.token)
	assert.EqualValues(t, 2, uaa.hits.Load())
}

func TestEndedContextNeverStartsATokenRequest(t *testing.T) {
	t.Parallel()

	uaa := newFakeUAA(t)
	manager := uaa.manager()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := manager.GetToken(ctx)
	require.ErrorIs(t, err, context.Canceled)

	_, err = manager.RefreshToken(ctx, "gen-1")
	require.ErrorIs(t, err, context.Canceled)

	assert.Zero(t, uaa.hits.Load())
}

// closedURL returns a URL on which nothing listens.
func closedURL(t *testing.T) string {
	t.Helper()

	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	address := listener.Addr().String()
	require.NoError(t, listener.Close())

	return "http://" + address + "/oauth/token"
}

func TestTokenErrorsNameUAAsAnswerAndNeverTheSecret(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		status      int
		body        string
		wantStatus  int
		wantCode    string
		wantDesc    string
		wantMessage []string
	}{
		"invalid client": {
			status:      http.StatusUnauthorized,
			body:        `{"error":"invalid_client","error_description":"Bad credentials"}`,
			wantStatus:  http.StatusUnauthorized,
			wantCode:    "invalid_client",
			wantDesc:    "Bad credentials",
			wantMessage: []string{"HTTP 401", "invalid_client", "Bad credentials", "ClientSecret"},
		},
		"server error with a plain body": {
			status:      http.StatusInternalServerError,
			body:        "  upstream exploded\n",
			wantStatus:  http.StatusInternalServerError,
			wantDesc:    "upstream exploded",
			wantMessage: []string{"HTTP 500", "upstream exploded", "UAA itself is failing", "health and logs"},
		},
		"no access token": {
			status:      http.StatusOK,
			body:        `{"token_type":"bearer"}`,
			wantStatus:  http.StatusOK,
			wantDesc:    "no access_token",
			wantMessage: []string{"HTTP 200", "no access_token"},
		},
		"not JSON": {
			status:      http.StatusOK,
			body:        `<html>login</html>`,
			wantStatus:  http.StatusOK,
			wantDesc:    "not a token",
			wantMessage: []string{"HTTP 200", "not a token"},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.WriteHeader(test.status)
				_, err := writer.Write([]byte(test.body))
				assert.NoError(t, err)
			}))
			defer server.Close()

			tokenURL := server.URL + "/oauth/token"
			manager := auth.NewOAuth2TokenManager(auth.OAuth2Config{
				Director:     testDirector,
				TokenURL:     tokenURL,
				ClientID:     testClientID,
				ClientSecret: testSecret,
				HTTPClient:   server.Client(),
			})

			_, err := manager.GetToken(context.Background())

			var authErr *boshapi.AuthError
			require.ErrorAs(t, err, &authErr)
			assert.Equal(t, boshapi.AuthStageToken, authErr.Stage)
			assert.Equal(t, testDirector, authErr.Director)
			assert.Equal(t, tokenURL, authErr.TokenURL)
			assert.Equal(t, test.wantStatus, authErr.StatusCode)
			assert.Equal(t, test.wantCode, authErr.Code)
			assert.Contains(t, authErr.Description, test.wantDesc)

			message := err.Error()
			for _, want := range append(test.wantMessage, testDirector, tokenURL) {
				assert.Contains(t, message, want)
			}

			assert.NotContains(t, message, testSecret, "the client secret never appears in an error")
		})
	}
}

func TestUnreachableUAAIsAnAuthError(t *testing.T) {
	t.Parallel()

	tokenURL := closedURL(t)
	manager := auth.NewOAuth2TokenManager(auth.OAuth2Config{
		Director:     testDirector,
		TokenURL:     tokenURL,
		ClientID:     testClientID,
		ClientSecret: testSecret,
		HTTPClient:   &http.Client{},
	})

	_, err := manager.GetToken(context.Background())
	require.Error(t, err)

	var authErr *boshapi.AuthError
	require.ErrorAs(t, err, &authErr)
	assert.Zero(t, authErr.StatusCode)

	var opErr *net.OpError
	require.ErrorAs(t, err, &opErr, "the network error stays reachable")
	assert.Contains(t, err.Error(), tokenURL)
	assert.Contains(t, err.Error(), "unreachable")
	assert.NotContains(t, err.Error(), testSecret)
}

// recordingLogger keeps every message and field it is given.
type recordingLogger struct {
	mu      sync.Mutex
	entries []string
}

func (l *recordingLogger) record(level, msg string, fields map[string]interface{}) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.entries = append(l.entries, fmt.Sprintf("%s %s %v", level, msg, fields))
}

func (l *recordingLogger) Debug(msg string, fields map[string]interface{}) {
	l.record("debug", msg, fields)
}
func (l *recordingLogger) Info(msg string, fields map[string]interface{}) {
	l.record("info", msg, fields)
}
func (l *recordingLogger) Warn(msg string, fields map[string]interface{}) {
	l.record("warn", msg, fields)
}
func (l *recordingLogger) Error(msg string, fields map[string]interface{}) {
	l.record("error", msg, fields)
}

func TestTokenLogsNeverHoldTheSecretOrTheToken(t *testing.T) {
	t.Parallel()

	uaa := newFakeUAA(t)
	logger := &recordingLogger{}
	manager := auth.NewOAuth2TokenManager(auth.OAuth2Config{
		Director:     testDirector,
		TokenURL:     uaa.tokenURL(),
		ClientID:     testClientID,
		ClientSecret: testSecret,
		HTTPClient:   uaa.server.Client(),
		Logger:       logger,
	})

	token, err := manager.GetToken(context.Background())
	require.NoError(t, err)

	logger.mu.Lock()
	defer logger.mu.Unlock()

	require.NotEmpty(t, logger.entries, "the token request is logged")

	for _, entry := range logger.entries {
		assert.NotContains(t, entry, testSecret)
		assert.NotContains(t, entry, token)
	}
}

func TestStaticTokenIsNeverRefreshed(t *testing.T) {
	t.Parallel()

	static := auth.StaticToken("fixed")

	token, err := static.GetToken(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "fixed", token)

	_, err = static.RefreshToken(context.Background(), "fixed")
	require.ErrorIs(t, err, boshapi.ErrStaticTokenCannotRefresh)
	assert.Contains(t, err.Error(), "supply a fresh AccessToken", "the error names the first remedy")
	assert.Contains(t, err.Error(), "drop AccessToken so that ClientID and ClientSecret are used",
		"the error names the second remedy")
}

func TestFixedResolverReturnsItsCredentials(t *testing.T) {
	t.Parallel()

	resolve := auth.Fixed(auth.Credentials{Username: "admin", Password: "password"})

	creds, err := resolve(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "admin", creds.Username)
	assert.Equal(t, "password", creds.Password)
	assert.Nil(t, creds.Tokens)
}

func TestTokenValidity(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		token *auth.Token
		want  bool
	}{
		"nil":                    {token: nil, want: false},
		"empty":                  {token: &auth.Token{}, want: false},
		"no expiry":              {token: &auth.Token{AccessToken: "a"}, want: true},
		"inside the 30s margin":  {token: &auth.Token{AccessToken: "a", ExpiresAt: time.Now().Add(29 * time.Second)}, want: false},
		"outside the 30s margin": {token: &auth.Token{AccessToken: "a", ExpiresAt: time.Now().Add(time.Minute)}, want: true},
		"expired an hour ago":    {token: &auth.Token{AccessToken: "a", ExpiresAt: time.Now().Add(-time.Hour)}, want: false},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, test.token.Valid())
		})
	}
}

// Compile-time checks that both token sources satisfy TokenManager.
var (
	_ auth.TokenManager = (*auth.OAuth2TokenManager)(nil)
	_ auth.TokenManager = auth.StaticToken("")
)

// echoingUAA answers every token request with an error whose body repeats the
// request's headers, as a proxy or WAF that echoes them would. asJSON puts the
// echo in a UAA error_description instead of a plain-text body.
func echoingUAA(t *testing.T, asJSON bool) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		var echo strings.Builder

		for name, values := range req.Header {
			fmt.Fprintf(&echo, "%s: %s\n", name, strings.Join(values, ","))
		}

		if asJSON {
			writer.Header().Set("Content-Type", "application/json")
			writer.WriteHeader(http.StatusBadRequest)

			body, err := json.Marshal(map[string]string{"error": "invalid_request", "error_description": echo.String()})
			assert.NoError(t, err)
			_, err = writer.Write(body)
			assert.NoError(t, err)

			return
		}

		writer.WriteHeader(http.StatusBadGateway)
		_, err := writer.Write([]byte(echo.String()))
		assert.NoError(t, err)
	}))
	t.Cleanup(server.Close)

	return server
}

func TestTokenErrorsNeverEchoTheCredentials(t *testing.T) {
	t.Parallel()

	encoded := base64.StdEncoding.EncodeToString([]byte(testClientID + ":" + testSecret))

	for name, asJSON := range map[string]bool{"plain text 502 body": false, "400 JSON error_description": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := echoingUAA(t, asJSON)
			manager := auth.NewOAuth2TokenManager(auth.OAuth2Config{
				Director:     testDirector,
				TokenURL:     server.URL + "/oauth/token",
				ClientID:     testClientID,
				ClientSecret: testSecret,
				HTTPClient:   server.Client(),
			})

			_, err := manager.GetToken(context.Background())

			var authErr *boshapi.AuthError
			require.ErrorAs(t, err, &authErr)
			assert.Contains(t, authErr.Description, "[REDACTED]", "the echo stays, with the credentials hidden")
			assert.Contains(t, authErr.Description, "Content-Type", "the rest of the echo is kept")

			for _, verb := range []string{"%v", "%+v", "%#v"} {
				shown := fmt.Sprintf(verb, authErr)
				assert.NotContains(t, shown, testSecret, verb)
				assert.NotContains(t, shown, encoded, verb)
				assert.NotContains(t, shown, "Basic "+encoded, verb)
			}

			assert.NotContains(t, err.Error(), testSecret)
			assert.NotContains(t, err.Error(), encoded)
		})
	}
}

// An answer that is not UAA's JSON becomes the description, cut to 1 KiB
// without splitting a character.
func TestTokenErrorDescriptionIsCutToItsLimit(t *testing.T) {
	t.Parallel()

	const limit = 1024

	atLimit := strings.Repeat("a", limit)

	for name, test := range map[string]struct{ body, want string }{
		"at the limit":   {body: atLimit, want: atLimit},
		"over the limit": {body: atLimit + "tail", want: atLimit},
		"a character across the limit": {
			body: atLimit[:limit-1] + "\u20ac" + "tail", want: atLimit[:limit-1],
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.WriteHeader(http.StatusBadGateway)
				_, err := io.WriteString(writer, test.body)
				assert.NoError(t, err)
			}))
			t.Cleanup(server.Close)

			manager := auth.NewOAuth2TokenManager(auth.OAuth2Config{
				Director:     testDirector,
				TokenURL:     server.URL + "/oauth/token",
				ClientID:     testClientID,
				ClientSecret: testSecret,
				HTTPClient:   server.Client(),
			})

			_, err := manager.GetToken(context.Background())

			var authErr *boshapi.AuthError

			require.ErrorAs(t, err, &authErr)
			assert.Equal(t, test.want, authErr.Description)
		})
	}
}

func TestTokenErrorsWithoutASecretRedactNothingElse(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusBadGateway)
		_, err := writer.Write([]byte("upstream timed out"))
		assert.NoError(t, err)
	}))
	t.Cleanup(server.Close)

	manager := auth.NewOAuth2TokenManager(auth.OAuth2Config{
		Director:   testDirector,
		TokenURL:   server.URL + "/oauth/token",
		ClientID:   testClientID,
		HTTPClient: server.Client(),
	})

	_, err := manager.GetToken(context.Background())

	var authErr *boshapi.AuthError
	require.ErrorAs(t, err, &authErr)
	assert.Equal(t, "upstream timed out", authErr.Description, "an empty secret must not redact every gap")
}

func TestTokenLogsRedactTheTokenURLPassword(t *testing.T) {
	t.Parallel()

	uaa := newFakeUAA(t)
	logger := &recordingLogger{}
	tokenURL := strings.Replace(uaa.tokenURL(), "://", "://uaa-user:hunter2-url-secret@", 1)
	manager := auth.NewOAuth2TokenManager(auth.OAuth2Config{
		Director:     testDirector,
		TokenURL:     tokenURL,
		ClientID:     testClientID,
		ClientSecret: testSecret,
		HTTPClient:   uaa.server.Client(),
		Logger:       logger,
	})

	_, err := manager.GetToken(context.Background())
	require.NoError(t, err)

	logger.mu.Lock()
	defer logger.mu.Unlock()

	require.NotEmpty(t, logger.entries)

	for _, entry := range logger.entries {
		assert.NotContains(t, entry, "hunter2-url-secret")
	}
}

// endedContextTries is how often a test repeats a call that, without the
// ended-context checks, wins a coin toss between the slot and the context.
const endedContextTries = 50

func TestEndedContextFailsEvenWithAValidCachedToken(t *testing.T) {
	t.Parallel()

	uaa := newFakeUAA(t)
	manager := uaa.manager()

	token, err := manager.GetToken(context.Background())
	require.NoError(t, err)
	require.Equal(t, "gen-1", token)

	ended, cancel := context.WithCancel(context.Background())
	cancel()

	// A cached token that differs from the stale one is returned without a
	// request, but only to a caller whose context is still live. Both slot
	// and context are ready for these callers, so a missing check lets the
	// slot win about half the time.
	for try := range endedContextTries {
		stale := "some-other-token"
		if try%2 == 0 {
			stale = ""
		}

		got, err := manager.RefreshToken(ended, stale)
		require.ErrorIs(t, err, context.Canceled, "try %d with stale %q got %q", try, stale, got)
		assert.Empty(t, got)
	}

	assert.EqualValues(t, 1, uaa.hits.Load(), "an ended context sends no token request")

	// The slot is free again, so a live caller still gets the cached token.
	got, err := manager.RefreshToken(context.Background(), "some-other-token")
	require.NoError(t, err)
	assert.Equal(t, "gen-1", got)
}
