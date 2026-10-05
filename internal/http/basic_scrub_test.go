package http_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/fivetwenty-io/boshapi/internal/auth"
	boshhttp "github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	basicUser     = "admin"
	basicPassword = "s3cret-Director-pa55word"
)

// basicPayload is the base64 that HTTP Basic puts after "Basic ".
var basicPayload = base64.StdEncoding.EncodeToString([]byte(basicUser + ":" + basicPassword))

// echoBasicHeaders is a director that requires HTTP Basic, and answers with
// status and a body that repeats the request headers.
func echoBasicHeaders(status int, asJSON bool) func(http.ResponseWriter, *http.Request) {
	echo := echoHeaders(status, asJSON)

	return func(writer http.ResponseWriter, req *http.Request) {
		user, password, ok := req.BasicAuth()
		if !ok || user != basicUser || password != basicPassword {
			writer.WriteHeader(http.StatusForbidden)

			return
		}

		echo(writer, req)
	}
}

func basicDirector(url string, opts ...boshhttp.Option) *boshhttp.Client {
	return boshhttp.NewClient(url, auth.Fixed(auth.Credentials{Username: basicUser, Password: basicPassword}), opts...)
}

// requireNoBasic fails when err, in any of the ways a caller prints it,
// shows the Basic credentials, and returns the *boshapi.APIError inside it.
func requireNoBasic(t *testing.T, err error) *boshapi.APIError {
	t.Helper()

	require.Error(t, err)

	var apiErr *boshapi.APIError

	require.ErrorAs(t, err, &apiErr)

	for name, shown := range map[string]string{
		"Error()": err.Error(),
		"%v":      fmt.Sprintf("%v", err),
		"%+v":     fmt.Sprintf("%+v", err),
		"%#v":     fmt.Sprintf("%#v", err),
		"api %v":  fmt.Sprintf("%v", apiErr),
		"api %+v": fmt.Sprintf("%+v", apiErr),
		"api %#v": fmt.Sprintf("%#v", apiErr),
	} {
		assert.NotContains(t, shown, basicPassword, "%s shows the password", name)
		assert.NotContains(t, shown, basicPayload, "%s shows the base64 payload", name)
		assert.NotContains(t, shown, "Basic "+basicPayload, "%s shows the Authorization value", name)
	}

	assert.NotContains(t, apiErr.Description, basicPassword)
	assert.NotContains(t, apiErr.Description, basicPayload)

	return apiErr
}

func TestEchoedBasicCredentialsAreHiddenInAPIError(t *testing.T) {
	t.Parallel()

	for name, asJSON := range map[string]bool{"plain text body": false, "JSON description": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server, _ := countingServer(t, echoBasicHeaders(http.StatusBadRequest, asJSON))

			_, err := basicDirector(server.URL).Get(context.Background(), "/deployments", nil)
			apiErr := requireNoBasic(t, err)

			assert.Contains(t, apiErr.Description, "Authorization: [REDACTED]")
		})
	}
}

func TestEchoedBasicCredentialsAreHiddenInA401(t *testing.T) {
	t.Parallel()

	server, hits := countingServer(t, echoBasicHeaders(http.StatusUnauthorized, false))

	_, err := basicDirector(server.URL).Get(context.Background(), "/deployments", nil)
	requireNoBasic(t, err)
	assert.EqualValues(t, 1, hits.Load(), "a Basic request is not resent")
}

func TestEchoedBasicCredentialsAreHiddenBeforeTheCut(t *testing.T) {
	t.Parallel()

	// Each secret starts a few bytes before the 1 KiB mark, so a cut that
	// came first would leave the front of it behind.
	tests := map[string]struct {
		padding int
		echoed  string
		front   string
	}{
		"payload":  {padding: 1010, echoed: " Basic " + basicPayload, front: basicPayload[:4]},
		"password": {padding: 1014, echoed: " pw: " + basicPassword, front: basicPassword[:4]},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server, _ := countingServer(t, func(writer http.ResponseWriter, _ *http.Request) {
				writer.WriteHeader(http.StatusBadGateway)

				padding := make([]byte, test.padding)
				for i := range padding {
					padding[i] = 'x'
				}

				_, _ = writer.Write(append(padding, []byte(test.echoed)...))
			})

			_, err := basicDirector(server.URL).Get(context.Background(), "/deployments", nil)
			apiErr := requireNoBasic(t, err)
			assert.NotContains(t, apiErr.Description, test.front)
		})
	}
}

func TestEchoedBasicCredentialsAreHiddenInADownloadError(t *testing.T) {
	t.Parallel()

	server, _ := countingServer(t, echoBasicHeaders(http.StatusInternalServerError, false))

	body, err := basicDirector(server.URL).GetStream(context.Background(), "/resources/abc", nil)
	require.Nil(t, body)

	apiErr := requireNoBasic(t, err)
	assert.Contains(t, apiErr.Description, "Authorization: [REDACTED]")
}

func TestEchoedBasicCredentialsAreHiddenInTheLastAnswerOfATransportError(t *testing.T) {
	t.Parallel()

	server, _ := countingServer(t, echoBasicHeaders(http.StatusServiceUnavailable, false))
	director := basicDirector(server.URL,
		boshhttp.WithRetryConfig(retriesForTests, 5*time.Second, 10*time.Second))

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	_, err := director.Get(ctx, "/deployments", nil)
	require.Error(t, err)

	var transportErr *boshapi.TransportError

	require.ErrorAs(t, err, &transportErr)
	require.NotNil(t, transportErr.LastAnswer)

	for name, shown := range map[string]string{
		"Error()":     err.Error(),
		"%+v":         fmt.Sprintf("%+v", err),
		"%#v":         fmt.Sprintf("%#v", err),
		"last answer": fmt.Sprintf("%#v", transportErr.LastAnswer),
	} {
		assert.NotContains(t, shown, basicPassword, "%s shows the password", name)
		assert.NotContains(t, shown, basicPayload, "%s shows the base64 payload", name)
	}

	assert.Contains(t, err.Error(), "[REDACTED]")
}
