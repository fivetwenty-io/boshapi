package client_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	. "github.com/fivetwenty-io/boshapi/internal/client"
	bhttp "github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	discoveryClientID = "director-client"
	discoverySecret   = "s3cr3t-never-shown"
	// discoveryCallers is how many goroutines race in the concurrency tests.
	discoveryCallers = 20
	// discoveryHangLimit frees a held handler that the test forgot.
	discoveryHangLimit = 5 * time.Second
	// discoveryWaitLimit bounds how long a caller whose context ends may
	// take to return.
	discoveryWaitLimit = 2 * time.Second
	tokenPrefix        = "gen-"
	firstBearer        = "Bearer gen-1"
	inMemoryDirector   = "https://director.example:25555"
	infoPath           = "/info"
)

// fakeDirector answers GET /info, POST /oauth/token, and GET /deployments.
// It issues tokens gen-1, gen-2, and so on, and accepts a bearer token only
// from generation minGen on.
type fakeDirector struct {
	t *testing.T
	// authType is the user_authentication type GET /info names.
	authType string
	// uaaURL is the UAA URL GET /info names. When it is empty and authType
	// is uaa, it is the fake's own URL.
	uaaURL    string
	omitUAA   bool
	expiresIn int

	minGen atomic.Int32
	gen    atomic.Int32

	infoHits     atomic.Int32
	tokenHits    atomic.Int32
	unauthorized atomic.Int32

	// info, when set, may answer GET /info itself and returns true if it did.
	info func(http.ResponseWriter, *http.Request) bool
	// rejecting, when set, runs before the fake answers 401.
	rejecting func(*http.Request)

	mu        sync.Mutex
	presented []string
	tokenAuth []string
	infoAuth  []string
}

func newFakeDirector(t *testing.T, authType string) *fakeDirector {
	t.Helper()

	fake := &fakeDirector{t: t, authType: authType, expiresIn: 3600}
	fake.minGen.Store(1)

	return fake
}

func (f *fakeDirector) ServeHTTP(writer http.ResponseWriter, req *http.Request) {
	writer.Header().Set("Content-Type", "application/json")

	switch req.URL.Path {
	case infoPath:
		f.serveInfo(writer, req)
	case "/oauth/token":
		f.serveToken(writer, req)
	default:
		f.serveDeployments(writer, req)
	}
}

func (f *fakeDirector) serveInfo(writer http.ResponseWriter, req *http.Request) {
	f.infoHits.Add(1)
	f.record(&f.infoAuth, req.Header.Get("Authorization"))

	if f.info != nil && f.info(writer, req) {
		return
	}

	uaaURL := f.uaaURL
	if uaaURL == "" && !f.omitUAA {
		scheme := "http"
		if req.TLS != nil {
			scheme = "https"
		}

		uaaURL = scheme + "://" + req.Host
	}

	writeString(f.t, writer, fmt.Sprintf(`{"name":"fake","user_authentication":{"type":%q,"options":{"url":%q}}}`,
		f.authType, uaaURL))
}

func (f *fakeDirector) serveToken(writer http.ResponseWriter, req *http.Request) {
	f.tokenHits.Add(1)
	f.record(&f.tokenAuth, req.Header.Get("Authorization"))

	gen := f.gen.Add(1)
	writeString(f.t, writer, fmt.Sprintf(`{"access_token":"%s%d","token_type":"bearer","expires_in":%d}`,
		tokenPrefix, gen, f.expiresIn))
}

func (f *fakeDirector) serveDeployments(writer http.ResponseWriter, req *http.Request) {
	header := req.Header.Get("Authorization")
	f.record(&f.presented, header)

	if f.accepts(header) {
		writeString(f.t, writer, `[]`)

		return
	}

	if f.rejecting != nil {
		f.rejecting(req)
	}

	f.unauthorized.Add(1)
	writer.WriteHeader(http.StatusUnauthorized)
}

func (f *fakeDirector) accepts(header string) bool {
	if header == basicHeader(discoveryClientID, discoverySecret) {
		return f.authType == "basic"
	}

	gen, err := strconv.Atoi(strings.TrimPrefix(header, "Bearer "+tokenPrefix))

	return err == nil && strings.HasPrefix(header, "Bearer "+tokenPrefix) && gen >= int(f.minGen.Load())
}

func (f *fakeDirector) record(into *[]string, value string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	*into = append(*into, value)
}

// seen returns a copy of the values recorded in from.
func (f *fakeDirector) seen(from *[]string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), *from...)
}

func basicHeader(user, password string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+password))
}

// startFake serves fake over plain HTTP and returns its URL.
func startFake(t *testing.T, fake *fakeDirector) string {
	t.Helper()

	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)

	return server.URL
}

// discoveringClient returns a client for directorURL with the test's client
// credentials and no retries.
func discoveringClient(t *testing.T, directorURL string, mode boshapi.AuthMode) *Client {
	t.Helper()

	client, err := New(context.Background(), &boshapi.Config{
		DirectorURL:  directorURL,
		ClientID:     discoveryClientID,
		ClientSecret: discoverySecret,
		Auth:         mode,
	})
	require.NoError(t, err)

	return client
}

func listDeployments(ctx context.Context, client *Client) error {
	_, err := client.Deployments().List(ctx, nil)

	return err //nolint:wrapcheck // the test reads the client's own error
}

// requireDiscoveryError asserts that err is a discovery AuthError that does
// not hold the client secret.
func requireDiscoveryError(t *testing.T, err error) {
	t.Helper()

	var authErr *boshapi.AuthError

	require.ErrorAs(t, err, &authErr)
	assert.Equal(t, boshapi.AuthStageDiscovery, authErr.Stage)
	assert.NotContains(t, err.Error(), discoverySecret, "an error must never hold the client secret")
}

func TestDiscoverUsesUAAWhenInfoSaysUAA(t *testing.T) {
	t.Parallel()

	fake := newFakeDirector(t, "uaa")
	client := discoveringClient(t, startFake(t, fake), boshapi.AuthDiscover)

	require.NoError(t, listDeployments(context.Background(), client))
	require.NoError(t, listDeployments(context.Background(), client))

	assert.EqualValues(t, 1, fake.infoHits.Load(), "a successful discovery is kept")
	assert.EqualValues(t, 1, fake.tokenHits.Load())
	assert.Equal(t, []string{firstBearer, firstBearer}, fake.seen(&fake.presented))
	assert.Equal(t, []string{basicHeader(discoveryClientID, discoverySecret)}, fake.seen(&fake.tokenAuth),
		"the token request authenticates the client with HTTP Basic")
	assert.Equal(t, []string{""}, fake.seen(&fake.infoAuth), "discovery reads GET /info without credentials")
}

func TestExplicitClientCredentialsDiscoverUAA(t *testing.T) {
	t.Parallel()

	fake := newFakeDirector(t, "uaa")
	client := discoveringClient(t, startFake(t, fake), boshapi.AuthFromConfig)

	require.NoError(t, listDeployments(context.Background(), client))
	assert.EqualValues(t, 1, fake.infoHits.Load())
	assert.Equal(t, []string{firstBearer}, fake.seen(&fake.presented))
}

func TestDiscoverUsesBasicWhenInfoSaysBasic(t *testing.T) {
	t.Parallel()

	fake := newFakeDirector(t, "basic")
	client := discoveringClient(t, startFake(t, fake), boshapi.AuthDiscover)

	require.NoError(t, listDeployments(context.Background(), client))
	assert.Equal(t, []string{basicHeader(discoveryClientID, discoverySecret)}, fake.seen(&fake.presented))
	assert.Zero(t, fake.tokenHits.Load())
}

func TestClientCredentialsRefuseABasicDirector(t *testing.T) {
	t.Parallel()

	fake := newFakeDirector(t, "basic")
	client := discoveringClient(t, startFake(t, fake), boshapi.AuthFromConfig)

	err := listDeployments(context.Background(), client)
	requireDiscoveryError(t, err)
	assert.Contains(t, err.Error(), "Set Config.Auth to AuthDiscover")
	assert.Empty(t, fake.seen(&fake.presented), "the request is never sent")
}

func TestUnsupportedAuthTypeIsADiscoveryError(t *testing.T) {
	t.Parallel()

	fake := newFakeDirector(t, "ldap")
	client := discoveringClient(t, startFake(t, fake), boshapi.AuthDiscover)

	err := listDeployments(context.Background(), client)
	requireDiscoveryError(t, err)
	assert.Contains(t, err.Error(), `type is "ldap"`)
	assert.Contains(t, err.Error(), "Check")
	assert.Empty(t, fake.seen(&fake.presented))
}

func TestUAAWithoutAURLIsADiscoveryError(t *testing.T) {
	t.Parallel()

	fake := newFakeDirector(t, "uaa")
	fake.omitUAA = true
	client := discoveringClient(t, startFake(t, fake), boshapi.AuthDiscover)

	err := listDeployments(context.Background(), client)
	requireDiscoveryError(t, err)
	require.ErrorIs(t, err, boshapi.ErrNoUAAEndpoint)
	assert.Zero(t, fake.tokenHits.Load())
}

func TestDiscoveryRunsUnderTheFirstCallsContext(t *testing.T) {
	t.Parallel()

	fake := newFakeDirector(t, "uaa")
	fake.info = func(_ http.ResponseWriter, req *http.Request) bool {
		select {
		case <-req.Context().Done():
		case <-time.After(discoveryHangLimit):
		}

		return true
	}
	client := discoveringClient(t, startFake(t, fake), boshapi.AuthDiscover)

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	start := time.Now()
	err := listDeployments(ctx, client)

	assert.Less(t, time.Since(start), discoveryWaitLimit)
	requireDiscoveryError(t, err)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Empty(t, fake.seen(&fake.presented))
}

func TestDiscoveryFailureIsRetriedOnTheNextCall(t *testing.T) {
	t.Parallel()

	var failed atomic.Bool

	fake := newFakeDirector(t, "uaa")
	fake.info = func(writer http.ResponseWriter, _ *http.Request) bool {
		if failed.CompareAndSwap(false, true) {
			writer.WriteHeader(http.StatusInternalServerError)

			return true
		}

		return false
	}
	client := discoveringClient(t, startFake(t, fake), boshapi.AuthDiscover)

	err := listDeployments(context.Background(), client)
	requireDiscoveryError(t, err)
	var apiErr *boshapi.APIError

	require.ErrorAs(t, err, &apiErr, "the director's answer is kept")
	assert.Equal(t, http.StatusInternalServerError, apiErr.StatusCode)

	require.NoError(t, listDeployments(context.Background(), client))
	assert.EqualValues(t, 2, fake.infoHits.Load())
}

func TestDiscoveryWhoseContextEndedIsNotKept(t *testing.T) {
	t.Parallel()

	fake := newFakeDirector(t, "uaa")
	fake.uaaURL = "https://uaa.example"

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// The answer to the first GET /info arrives whole, but the caller's
	// context ends while it is on its way.
	var ended atomic.Bool

	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == infoPath && ended.CompareAndSwap(false, true) {
			cancel()
		}

		recorder := httptest.NewRecorder()
		fake.ServeHTTP(recorder, req)

		resp := recorder.Result()
		resp.Request = req

		return resp, nil
	})

	httpClient := &http.Client{Transport: transport}
	client, err := NewWithClients(&boshapi.Config{
		DirectorURL:  inMemoryDirector,
		ClientID:     discoveryClientID,
		ClientSecret: discoverySecret,
		Auth:         boshapi.AuthDiscover,
	}, &bhttp.Clients{JSON: httpClient, Stream: httpClient})
	require.NoError(t, err)

	err = listDeployments(ctx, client)
	requireDiscoveryError(t, err)
	require.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, fake.tokenHits.Load())

	require.NoError(t, listDeployments(context.Background(), client))
	assert.EqualValues(t, 2, fake.infoHits.Load(), "the ended discovery was not kept")
}

func TestGetInfoNeverTriggersDiscovery(t *testing.T) {
	t.Parallel()

	fake := newFakeDirector(t, "uaa")
	client := discoveringClient(t, startFake(t, fake), boshapi.AuthDiscover)

	for range 2 {
		info, err := client.GetInfo(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "fake", info.Name)
	}

	assert.Equal(t, []string{"", ""}, fake.seen(&fake.infoAuth), "GetInfo sends no credentials")
	assert.Zero(t, fake.tokenHits.Load())

	require.NoError(t, listDeployments(context.Background(), client))
	assert.EqualValues(t, 3, fake.infoHits.Load(), "the first authenticated call still discovers")
}

func TestConcurrentFirstCallsDiscoverOnce(t *testing.T) {
	t.Parallel()

	fake := newFakeDirector(t, "uaa")
	fake.info = func(http.ResponseWriter, *http.Request) bool {
		time.Sleep(50 * time.Millisecond)

		return false
	}
	client := discoveringClient(t, startFake(t, fake), boshapi.AuthDiscover)

	for _, err := range raceCalls(client) {
		require.NoError(t, err)
	}

	assert.EqualValues(t, 1, fake.infoHits.Load())
	assert.EqualValues(t, 1, fake.tokenHits.Load())
}

// raceCalls lists deployments from discoveryCallers goroutines at once and
// returns their errors.
func raceCalls(client *Client) []error {
	var (
		group sync.WaitGroup
		start = make(chan struct{})
		errs  = make([]error, discoveryCallers)
	)

	for caller := range discoveryCallers {
		group.Go(func() {
			<-start

			errs[caller] = listDeployments(context.Background(), client)
		})
	}

	close(start)
	group.Wait()

	return errs
}

func TestDirector401RefreshesTheToken(t *testing.T) {
	t.Parallel()

	fake := newFakeDirector(t, "uaa")
	client := discoveringClient(t, startFake(t, fake), boshapi.AuthDiscover)

	require.NoError(t, listDeployments(context.Background(), client))

	// The director stops accepting generation 1, as after a UAA key
	// rotation, although the token has not expired.
	fake.minGen.Store(2)

	require.NoError(t, listDeployments(context.Background(), client))
	assert.Equal(t, []string{firstBearer, firstBearer, "Bearer gen-2"}, fake.seen(&fake.presented))
	assert.EqualValues(t, 2, fake.tokenHits.Load())
}

func TestConcurrent401sRefreshOnce(t *testing.T) {
	t.Parallel()

	// Hold every rejected request until all of them carry generation 1, so
	// that every caller asks for a refresh of the same stale token.
	var (
		arrived atomic.Int32
		release = make(chan struct{})
	)

	fake := newFakeDirector(t, "uaa")
	fake.rejecting = func(*http.Request) {
		if arrived.Add(1) == discoveryCallers {
			close(release)
		}

		select {
		case <-release:
		case <-time.After(discoveryHangLimit):
		}
	}
	client := discoveringClient(t, startFake(t, fake), boshapi.AuthDiscover)

	require.NoError(t, listDeployments(context.Background(), client))
	fake.minGen.Store(2)

	for _, err := range raceCalls(client) {
		require.NoError(t, err)
	}

	assert.EqualValues(t, discoveryCallers, fake.unauthorized.Load())
	assert.EqualValues(t, 2, fake.tokenHits.Load(), "one token to start and one refresh for all twenty 401s")
}

func TestDiscoveryWaiterLeavesWhenItsContextEnds(t *testing.T) {
	t.Parallel()

	held := make(chan struct{})
	release := make(chan struct{})

	fake := newFakeDirector(t, "uaa")
	fake.info = func(http.ResponseWriter, *http.Request) bool {
		close(held)

		select {
		case <-release:
		case <-time.After(discoveryHangLimit):
		}

		return false
	}
	client := discoveringClient(t, startFake(t, fake), boshapi.AuthDiscover)

	winner := make(chan error, 1)

	go func() { winner <- listDeployments(context.Background(), client) }()

	<-held

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	err := listDeployments(ctx, client)

	assert.Less(t, time.Since(start), discoveryWaitLimit)
	requireDiscoveryError(t, err)
	require.ErrorIs(t, err, context.DeadlineExceeded)

	close(release)
	require.NoError(t, <-winner)
	assert.EqualValues(t, 1, fake.infoHits.Load())
}

func TestDiscoveryWinnersContextEndingDoesNotFailTheWaiters(t *testing.T) {
	t.Parallel()

	var first atomic.Bool

	held := make(chan struct{})

	fake := newFakeDirector(t, "uaa")
	fake.info = func(_ http.ResponseWriter, req *http.Request) bool {
		if !first.CompareAndSwap(false, true) {
			return false
		}

		close(held)

		select {
		case <-req.Context().Done():
		case <-time.After(discoveryHangLimit):
		}

		return true
	}
	client := discoveringClient(t, startFake(t, fake), boshapi.AuthDiscover)

	ctx, cancel := context.WithCancel(context.Background())
	winner := make(chan error, 1)

	go func() { winner <- listDeployments(ctx, client) }()

	<-held

	waiter := make(chan error, 1)

	go func() { waiter <- listDeployments(context.Background(), client) }()

	cancel()

	require.ErrorIs(t, <-winner, context.Canceled)
	require.NoError(t, <-waiter, "the waiter discovers under its own context")
	assert.EqualValues(t, 2, fake.infoHits.Load())
}

func TestEndedContextNeverStartsADiscovery(t *testing.T) {
	t.Parallel()

	fake := newFakeDirector(t, "uaa")
	client := discoveringClient(t, startFake(t, fake), boshapi.AuthDiscover)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := listDeployments(ctx, client)
	requireDiscoveryError(t, err)
	require.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, fake.infoHits.Load())
}

func TestExpiredTokenIsReplacedBeforeTheCall(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFakeDirector(t, "uaa")
		fake.uaaURL = "https://uaa.example"
		// The client treats a token as expired 30 seconds early, so this
		// one is good for one second.
		fake.expiresIn = 31

		httpClient := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			recorder := httptest.NewRecorder()
			fake.ServeHTTP(recorder, req)

			resp := recorder.Result()
			resp.Request = req

			return resp, nil
		})}

		client, err := NewWithClients(&boshapi.Config{
			DirectorURL:  inMemoryDirector,
			ClientID:     discoveryClientID,
			ClientSecret: discoverySecret,
		}, &bhttp.Clients{JSON: httpClient, Stream: httpClient})
		require.NoError(t, err)

		require.NoError(t, listDeployments(context.Background(), client))

		time.Sleep(500 * time.Millisecond)
		require.NoError(t, listDeployments(context.Background(), client))

		time.Sleep(time.Second)
		require.NoError(t, listDeployments(context.Background(), client))

		assert.Equal(t, []string{firstBearer, firstBearer, "Bearer gen-2"}, fake.seen(&fake.presented))
		assert.Zero(t, fake.unauthorized.Load(), "the token was replaced before the director could reject it")
	})
}

func TestTokenURLSkipsDiscovery(t *testing.T) {
	t.Parallel()

	fake := newFakeDirector(t, "uaa")
	directorURL := startFake(t, fake)

	client, err := New(context.Background(), &boshapi.Config{
		DirectorURL:  directorURL,
		ClientID:     discoveryClientID,
		ClientSecret: discoverySecret,
		TokenURL:     directorURL + "/oauth/token",
	})
	require.NoError(t, err)

	require.NoError(t, listDeployments(context.Background(), client))
	assert.Zero(t, fake.infoHits.Load())
	assert.EqualValues(t, 1, fake.tokenHits.Load())
}

func TestAccessTokenComesFirstAndIsNeverRefreshed(t *testing.T) {
	t.Parallel()

	fake := newFakeDirector(t, "uaa")

	client, err := New(context.Background(), &boshapi.Config{
		DirectorURL:  startFake(t, fake),
		AccessToken:  "old-token",
		ClientID:     discoveryClientID,
		ClientSecret: discoverySecret,
	})
	require.NoError(t, err)

	err = listDeployments(context.Background(), client)
	require.ErrorIs(t, err, boshapi.ErrStaticTokenCannotRefresh)
	assert.True(t, boshapi.IsUnauthorized(err))
	assert.Equal(t, []string{"Bearer old-token"}, fake.seen(&fake.presented))
	assert.Zero(t, fake.infoHits.Load())
	assert.Zero(t, fake.tokenHits.Load())
}

func TestUsernameAndPasswordUseBasic(t *testing.T) {
	t.Parallel()

	fake := newFakeDirector(t, "basic")

	client, err := New(context.Background(), &boshapi.Config{
		DirectorURL: startFake(t, fake),
		Username:    discoveryClientID,
		Password:    discoverySecret,
	})
	require.NoError(t, err)

	require.NoError(t, listDeployments(context.Background(), client))
	assert.Zero(t, fake.infoHits.Load())
}

func TestAuthDiscoverRefusesOtherCredentials(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		config boshapi.Config
		want   string
	}{
		"no client ID":     {config: boshapi.Config{ClientSecret: discoverySecret}, want: "needs both ClientID and ClientSecret"},
		"no client secret": {config: boshapi.Config{ClientID: discoveryClientID}, want: "needs both ClientID and ClientSecret"},
		"access token":     {config: boshapi.Config{AccessToken: "token"}, want: "AccessToken"},
		"token URL":        {config: boshapi.Config{TokenURL: "https://uaa.example/oauth/token"}, want: "TokenURL"},
		"username":         {config: boshapi.Config{Username: "admin"}, want: "Username"},
		"password":         {config: boshapi.Config{Password: "password"}, want: "Password"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			config := test.config
			config.DirectorURL = inMemoryDirector
			config.Auth = boshapi.AuthDiscover

			if !strings.HasPrefix(name, "no client") {
				config.ClientID, config.ClientSecret = discoveryClientID, discoverySecret
			}

			_, err := New(context.Background(), &config)
			require.ErrorIs(t, err, boshapi.ErrInvalidAuthConfig)
			assert.Contains(t, err.Error(), test.want)
			assert.NotContains(t, err.Error(), discoverySecret)
		})
	}
}

func TestUnknownAuthModeIsRefused(t *testing.T) {
	t.Parallel()

	_, err := New(context.Background(), &boshapi.Config{
		DirectorURL: inMemoryDirector,
		Auth:        boshapi.AuthMode(7),
	})
	require.ErrorIs(t, err, boshapi.ErrInvalidAuthConfig)
	assert.Contains(t, err.Error(), "Config.Auth is 7")
}

// testCA is a certificate authority that signs a certificate for 127.0.0.1.
type testCA struct {
	pem  string
	leaf tls.Certificate
}

func newTestCA(t *testing.T) testCA {
	t.Helper()

	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	caTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "test UAA CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
	}

	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	require.NoError(t, err)

	caCert, err := x509.ParseCertificate(caDER)
	require.NoError(t, err)

	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	leafTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "uaa"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
	}

	leafDER, err := x509.CreateCertificate(rand.Reader, leafTemplate, caCert, &leafKey.PublicKey, caKey)
	require.NoError(t, err)

	return testCA{
		pem:  string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})),
		leaf: tls.Certificate{Certificate: [][]byte{leafDER}, PrivateKey: leafKey},
	}
}

func TestPrivateCAIsTrustedByTheTokenClient(t *testing.T) {
	t.Parallel()

	uaaCA := newTestCA(t)
	uaaFake := newFakeDirector(t, "uaa")

	uaa := httptest.NewUnstartedServer(uaaFake)
	uaa.TLS = &tls.Config{Certificates: []tls.Certificate{uaaCA.leaf}, MinVersion: tls.VersionTLS12}
	uaa.Config.ErrorLog = discardLog()
	uaa.StartTLS()
	t.Cleanup(uaa.Close)

	fake := newFakeDirector(t, "uaa")
	fake.uaaURL = uaa.URL

	director := httptest.NewUnstartedServer(fake)
	director.Config.ErrorLog = discardLog()
	director.StartTLS()
	t.Cleanup(director.Close)

	directorPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: director.Certificate().Raw}))

	trusted, err := New(context.Background(), &boshapi.Config{
		DirectorURL:  director.URL,
		ClientID:     discoveryClientID,
		ClientSecret: discoverySecret,
		CACert:       directorPEM + uaaCA.pem,
	})
	require.NoError(t, err)

	require.NoError(t, listDeployments(context.Background(), trusted))
	assert.EqualValues(t, 1, uaaFake.tokenHits.Load())
	assert.Zero(t, fake.tokenHits.Load())

	untrusted, err := New(context.Background(), &boshapi.Config{
		DirectorURL:  director.URL,
		ClientID:     discoveryClientID,
		ClientSecret: discoverySecret,
		CACert:       directorPEM,
	})
	require.NoError(t, err)

	err = listDeployments(context.Background(), untrusted)

	var authErr *boshapi.AuthError

	require.ErrorAs(t, err, &authErr)
	assert.Equal(t, boshapi.AuthStageToken, authErr.Stage)
	assert.Equal(t, uaa.URL+"/oauth/token", authErr.TokenURL)

	var unknownAuthority x509.UnknownAuthorityError

	require.ErrorAs(t, err, &unknownAuthority)
	assert.Contains(t, err.Error(), "CACert")
	assert.NotContains(t, err.Error(), discoverySecret)
	assert.EqualValues(t, 1, uaaFake.tokenHits.Load(), "the untrusted UAA never got the secret")
}

// discardLog keeps the TLS handshake failures the negative case causes out of
// the test output.
func discardLog() *log.Logger {
	return log.New(io.Discard, "", 0)
}

// capturedLogs keeps every message and field it is given.
type capturedLogs struct {
	mu      sync.Mutex
	entries []string
}

func (l *capturedLogs) record(msg string, fields map[string]interface{}) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.entries = append(l.entries, fmt.Sprintf("%s %v", msg, fields))
}

func (l *capturedLogs) Debug(msg string, fields map[string]interface{}) { l.record(msg, fields) }
func (l *capturedLogs) Info(msg string, fields map[string]interface{})  { l.record(msg, fields) }
func (l *capturedLogs) Warn(msg string, fields map[string]interface{})  { l.record(msg, fields) }
func (l *capturedLogs) Error(msg string, fields map[string]interface{}) { l.record(msg, fields) }

func TestDiscoveryLogsRedactThePasswordInUAAsURL(t *testing.T) {
	t.Parallel()

	const urlSecret = "hunter2-url-secret"

	fake := newFakeDirector(t, "uaa")
	fake.uaaURL = "http://uaa-user:" + urlSecret + "@127.0.0.1:1"

	logs := &capturedLogs{}

	client, err := New(context.Background(), &boshapi.Config{
		DirectorURL:  startFake(t, fake),
		ClientID:     discoveryClientID,
		ClientSecret: discoverySecret,
		Auth:         boshapi.AuthDiscover,
		Logger:       logs,
	})
	require.NoError(t, err)

	// The token request goes to a closed port, so the call fails after
	// discovery logged the token URL.
	require.Error(t, listDeployments(context.Background(), client))

	logs.mu.Lock()
	defer logs.mu.Unlock()

	require.NotEmpty(t, logs.entries)

	var logged bool

	for _, entry := range logs.entries {
		assert.NotContains(t, entry, urlSecret)

		logged = logged || strings.Contains(entry, "token_url")
	}

	assert.True(t, logged, "discovery logs the token URL")
}
