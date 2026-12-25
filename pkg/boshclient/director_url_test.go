package boshclient_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/fivetwenty-io/boshapi/pkg/boshclient"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Credentials the tests put in a URL, which nothing may show.
const (
	urlUsername = "url-user"
	urlPassword = "hunter2"
)

func TestNewRefusesADirectorURLItWouldNotUseWhole(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		url  string
		want string
	}{
		"path":                       {url: "https://gateway.example.com/bosh", want: "has a path"},
		"path, no scheme":            {url: "gateway.example.com/bosh/", want: "has a path"},
		"query":                      {url: "https://bosh.example.com?team=a", want: "has a query"},
		"query after a slash":        {url: "https://bosh.example.com/?team=a", want: "has a query"},
		"fragment":                   {url: "https://bosh.example.com#top", want: "has a fragment"},
		"another scheme":             {url: "ftp://bosh.example.com", want: `scheme "ftp"`},
		"no host":                    {url: "https://", want: "names no host"},
		"only a slash":               {url: "/", want: "names no host"},
		"a port that is not one":     {url: "https://bosh.example.com:25x55", want: `":25x55"`},
		"an escape in the password":  {url: "https://admin:p%zzhunter2@bosh.example.com", want: "invalid URL escape"},
		"a hash in the password":     {url: "https://admin:hunter2#x@bosh.example.com", want: "percent-encode"},
		"a slash in the password":    {url: "https://admin:hunter2/x@bosh.example.com", want: "percent-encode"},
		"digits, then a slash":       {url: "https://admin:4711/hunter2@bosh.example.com", want: "has a path"},
		"a path beside a password":   {url: "https://admin:hunter2@bosh.example.com/bosh", want: "https://bosh.example.com/bosh"},
		"a secret held in the query": {url: "https://bosh.example.com/?token=hunter2", want: "has a query"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := boshclient.New(context.Background(), &boshapi.Config{DirectorURL: test.url, AccessToken: "token"})
			require.ErrorIs(t, err, boshapi.ErrInvalidDirectorURL)
			assert.Contains(t, err.Error(), test.want)

			for _, secret := range []string{urlPassword, "4711", "%zz"} {
				assert.NotContains(t, err.Error(), secret)
			}
		})
	}
}

func TestNewReadsTheDirectorURLWithoutRegardToTheCaseOfItsScheme(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writeString(t, writer, `[]`)
	}))
	defer server.Close()

	for _, prefix := range []string{"HTTP://", "Http://", "http://"} {
		director, err := boshclient.New(context.Background(), &boshapi.Config{
			DirectorURL: prefix + strings.TrimPrefix(server.URL, "http://") + "/",
			AccessToken: "token",
		})
		require.NoError(t, err, prefix)

		_, err = director.Deployments().List(context.Background(), nil)
		require.NoError(t, err, prefix)
	}
}

func TestNewSendsToHTTPSWhenTheDirectorURLHasNoScheme(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writeString(t, writer, `[]`)
	}))
	defer server.Close()

	host := strings.TrimPrefix(server.URL, "https://")

	for _, directorURL := range []string{host, host + "/", "admin:hunter2@" + host} {
		director, err := boshclient.New(context.Background(), &boshapi.Config{
			DirectorURL: directorURL, AccessToken: "token", SkipTLSVerify: true,
		})
		require.NoError(t, err, directorURL)

		_, err = director.Deployments().List(context.Background(), nil)
		require.NoError(t, err, directorURL)
	}
}

// withURLCredentials returns rawURL with the test's credentials in it.
func withURLCredentials(rawURL string) string {
	return strings.Replace(rawURL, "://", "://"+urlUsername+":"+urlPassword+"@", 1)
}

func TestCredentialsInTheDirectorURLAreSentAndNeverShown(t *testing.T) {
	t.Parallel()

	var status int

	server := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		username, password, _ := req.BasicAuth()
		assert.Equal(t, urlUsername, username)
		assert.Equal(t, urlPassword, password)

		writer.Header().Set("Location", "/login")
		writer.WriteHeader(status)
		// The proxy in front of a director may echo what it was sent.
		writeString(t, writer, "refused "+req.Header.Get("Authorization")+" with password "+password)
	}))
	server.Start()

	defer server.Close()

	payload := strings.TrimPrefix(basicHeader(urlUsername, urlPassword), "Basic ")

	for _, answer := range []int{http.StatusFound, http.StatusOK, http.StatusBadRequest} {
		status = answer
		logger := &recordingLogger{}

		director, err := boshclient.New(context.Background(), &boshapi.Config{
			DirectorURL: withURLCredentials(server.URL), Logger: logger, Debug: true,
		})
		require.NoError(t, err)

		_, mutationErr := director.Deployments().Delete(context.Background(), "cf", nil)
		_, infoErr := director.GetInfo(context.Background())
		_, downloadErr := director.Resources().Download(context.Background(), "abc")

		text := fmt.Sprint(logger.text(), mutationErr, infoErr, downloadErr)

		require.Error(t, mutationErr)
		assert.Contains(t, text, strings.TrimPrefix(server.URL, "http://"), "the host is still named")

		for _, secret := range []string{urlUsername, urlPassword, payload} {
			assert.NotContains(t, text, secret, answer)
		}
	}
}

func TestCredentialsInTheDirectorURLAreNotShownWhenARequestFails(t *testing.T) {
	t.Parallel()

	const closed = "http://" + urlUsername + ":" + urlPassword + "@127.0.0.1:1"

	tests := map[string]boshapi.Config{
		"the director is down":       {},
		"UAA is down":                {ClientID: testClientID, ClientSecret: testClientSecret, TokenURL: "http://127.0.0.1:1/oauth/token"},
		"discovery fails":            {ClientID: testClientID, ClientSecret: testClientSecret},
		"the token URL is malformed": {ClientID: testClientID, ClientSecret: testClientSecret, TokenURL: "https://uaa:p%zz" + urlPassword + "@uaa.example.com/oauth/token"},
	}

	for name, config := range tests {
		logger := &recordingLogger{}
		config.DirectorURL, config.Logger, config.Debug = closed, logger, true

		director, err := boshclient.New(context.Background(), &config)
		require.NoError(t, err, name)

		_, err = director.Deployments().List(context.Background(), nil)
		require.Error(t, err, name)

		for _, text := range []string{err.Error(), logger.text()} {
			assert.NotContains(t, text, urlUsername, name)
			assert.NotContains(t, text, urlPassword, name)
			assert.NotContains(t, text, "%zz", name)
		}
	}
}

func TestCredentialsInTheDirectorURLAreNotShownWhenTheConfigIsRefused(t *testing.T) {
	t.Parallel()

	tests := map[string]boshapi.Config{
		"a negative cap":     {MaxResponseBytes: -1},
		"ignored TLS fields": {HTTPClient: &http.Client{}, SkipTLSVerify: true},
		"a damaged CA":       {CACert: "-----BEGIN CERTIFICATE-----"},
		"half a credential":  {ClientID: testClientID},
		"discover alone":     {Auth: boshapi.AuthDiscover},
		"discover and token": {Auth: boshapi.AuthDiscover, ClientID: testClientID, ClientSecret: testClientSecret, AccessToken: "token"},
		"an unknown mode":    {Auth: boshapi.AuthMode(9)},
	}

	for name, config := range tests {
		config.DirectorURL = withURLCredentials("https://bosh.example.com:25555")

		_, err := boshclient.New(context.Background(), &config)
		require.Error(t, err, name)
		assert.Contains(t, err.Error(), "https://bosh.example.com:25555", name)
		assert.NotContains(t, err.Error(), urlUsername, name)
		assert.NotContains(t, err.Error(), urlPassword, name)
	}
}
