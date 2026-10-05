package http_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fivetwenty-io/boshapi/internal/auth"
	boshhttp "github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// secretToken is a bearer token that no error may repeat.
const secretToken = "eyJhbGciOiJSUzI1NiJ9.sensitive-payload.sensitive-signature"

// echoHeaders answers with status and a body that repeats the request
// headers, as a misconfigured director or a debugging proxy does.
func echoHeaders(status int, asJSON bool) func(http.ResponseWriter, *http.Request) {
	return func(writer http.ResponseWriter, req *http.Request) {
		var headers bytes.Buffer

		_ = req.Header.Write(&headers)

		writer.WriteHeader(status)

		if asJSON {
			_, _ = fmt.Fprintf(writer, `{"code":40001,"description":%q}`, "bad request: "+headers.String())

			return
		}

		_, _ = writer.Write(headers.Bytes())
	}
}

// requireNoToken fails when err, in any of the ways a caller prints it,
// shows the token, and returns the *boshapi.APIError inside it.
func requireNoToken(t *testing.T, err error, tokens ...string) *boshapi.APIError {
	t.Helper()

	require.Error(t, err)

	var apiErr *boshapi.APIError

	require.ErrorAs(t, err, &apiErr)

	for _, token := range tokens {
		for name, shown := range map[string]string{
			"Error()": err.Error(),
			"%v":      fmt.Sprintf("%v", err),
			"%+v":     fmt.Sprintf("%+v", err),
			"%#v":     fmt.Sprintf("%#v", err),
			"api %v":  fmt.Sprintf("%v", apiErr),
			"api %+v": fmt.Sprintf("%+v", apiErr),
			"api %#v": fmt.Sprintf("%#v", apiErr),
		} {
			assert.NotContains(t, shown, token, "%s shows the token", name)
			assert.NotContains(t, shown, "Bearer "+token, "%s shows the Authorization value", name)
		}

		assert.NotContains(t, apiErr.Description, token)
	}

	return apiErr
}

func tokenDirector(url string, tokens auth.TokenManager, opts ...boshhttp.Option) *boshhttp.Client {
	return boshhttp.NewClient(url, auth.Fixed(auth.Credentials{Tokens: tokens}), opts...)
}

func TestEchoedBearerTokenIsHiddenInAPIError(t *testing.T) {
	t.Parallel()

	for name, asJSON := range map[string]bool{"plain text body": false, "JSON description": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server, _ := countingServer(t, echoHeaders(http.StatusBadRequest, asJSON))
			director := tokenDirector(server.URL, auth.StaticToken(secretToken))

			_, err := director.Get(context.Background(), "/deployments", nil)
			apiErr := requireNoToken(t, err, secretToken)

			assert.Contains(t, apiErr.Description, "Authorization: [REDACTED]")
		})
	}
}

func TestEchoedBearerTokenIsHiddenBeforeTheCut(t *testing.T) {
	t.Parallel()

	// The token starts a few bytes before the 1 KiB mark, so a cut that came
	// first would leave the front of it behind.
	server, _ := countingServer(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusBadGateway)

		padding := make([]byte, 1020)
		for i := range padding {
			padding[i] = 'x'
		}

		_, _ = writer.Write(append(padding, []byte(" Bearer "+secretToken)...))
	})
	director := tokenDirector(server.URL, auth.StaticToken(secretToken))

	_, err := director.Get(context.Background(), "/deployments", nil)
	requireNoToken(t, err, secretToken, secretToken[:8])
}

func TestEchoedBearerTokenIsHiddenWhenARefreshFails(t *testing.T) {
	t.Parallel()

	server, _ := countingServer(t, echoHeaders(http.StatusUnauthorized, false))
	tokens := &rotatingTokens{current: secretToken, err: errUAADown}
	director := tokenDirector(server.URL, tokens)

	_, err := director.Post(context.Background(), "/deployments", nil)
	require.ErrorIs(t, err, errUAADown)
	requireNoToken(t, err, secretToken)
}

func TestEchoedBearerTokenIsHiddenWhenTheResendIsRefusedToo(t *testing.T) {
	t.Parallel()

	const freshToken = "fresh.sensitive-payload.sensitive-signature"

	server, hits := countingServer(t, echoHeaders(http.StatusUnauthorized, false))
	tokens := &rotatingTokens{current: secretToken, next: freshToken}
	director := tokenDirector(server.URL, tokens)

	_, err := director.Get(context.Background(), "/deployments", nil)
	assert.EqualValues(t, 2, hits.Load())
	requireNoToken(t, err, secretToken, freshToken)
}

func TestEchoedBearerTokenIsHiddenInADownloadError(t *testing.T) {
	t.Parallel()

	server, _ := countingServer(t, echoHeaders(http.StatusInternalServerError, false))
	director := tokenDirector(server.URL, auth.StaticToken(secretToken))

	body, err := director.GetStream(context.Background(), "/resources/abc", nil)
	require.Nil(t, body)

	apiErr := requireNoToken(t, err, secretToken)
	assert.Contains(t, apiErr.Description, "Authorization: [REDACTED]")
}

func TestEchoedBearerTokenIsHiddenInTheLastAnswerOfATransportError(t *testing.T) {
	t.Parallel()

	server, _ := countingServer(t, echoHeaders(http.StatusServiceUnavailable, false))
	director := tokenDirector(server.URL, auth.StaticToken(secretToken),
		boshhttp.WithRetryConfig(retriesForTests, 5*time.Second, 10*time.Second))

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	_, err := director.Get(ctx, "/deployments", nil)
	require.Error(t, err)

	var transportErr *boshapi.TransportError

	require.ErrorAs(t, err, &transportErr)
	require.NotNil(t, transportErr.LastAnswer)
	assert.NotContains(t, transportErr.LastAnswer.Description, secretToken)
	assert.NotContains(t, err.Error(), secretToken)
	assert.NotContains(t, fmt.Sprintf("%+v", err), secretToken)
	assert.NotContains(t, fmt.Sprintf("%#v", transportErr.LastAnswer), secretToken)
	assert.Contains(t, err.Error(), "[REDACTED]")
}

func TestARequestWithoutATokenKeepsTheBodyAsItIs(t *testing.T) {
	t.Parallel()

	server, _ := countingServer(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(writer, "send Authorization: Bearer <token>")
	})
	director := boshhttp.NewClient(server.URL, nil)

	_, err := director.Get(context.Background(), "/deployments", nil)

	var apiErr *boshapi.APIError

	require.True(t, errors.As(err, &apiErr))
	assert.Equal(t, "send Authorization: Bearer <token>", apiErr.Description)
}

// longEcho answers with status and a body in which the Authorization value
// starts a few bytes before the 1 KiB mark and runs well past it, followed
// by more text, so a cut at any size under about 1.1 KiB lands inside it.
func longEcho(status int) func(http.ResponseWriter, *http.Request) {
	return func(writer http.ResponseWriter, req *http.Request) {
		writer.WriteHeader(status)

		_, _ = io.WriteString(writer,
			strings.Repeat("x", 1000)+" "+req.Header.Get("Authorization")+" "+strings.Repeat("y", 2000))
	}
}

func TestEchoedBearerTokenThatStraddlesTheCutIsHiddenInTheLastAnswer(t *testing.T) {
	t.Parallel()

	server, _ := countingServer(t, longEcho(http.StatusServiceUnavailable))
	director := tokenDirector(server.URL, auth.StaticToken(secretToken),
		boshhttp.WithRetryConfig(retriesForTests, 5*time.Second, 10*time.Second))

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	_, err := director.Get(ctx, "/deployments", nil)

	var transportErr *boshapi.TransportError

	require.ErrorAs(t, err, &transportErr)
	require.NotNil(t, transportErr.LastAnswer)

	// A token cut at byte 1025 leaves its front behind, and the front is
	// enough to identify it.
	for _, shown := range []string{transportErr.LastAnswer.Description, err.Error(), fmt.Sprintf("%+v", err)} {
		assert.NotContains(t, shown, secretToken[:8])
	}

	assert.Contains(t, transportErr.LastAnswer.Description, "[REDACTED]")
}

func TestEchoedBearerTokenIsHiddenInATaskAnswerError(t *testing.T) {
	t.Parallel()

	for name, handler := range map[string]func(http.ResponseWriter, *http.Request){
		"short body": echoHeaders(http.StatusOK, false),
		"long body":  longEcho(http.StatusOK),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server, _ := countingServer(t, handler)
			director := tokenDirector(server.URL, auth.StaticToken(secretToken))

			resp, err := director.PostYAML(context.Background(), "/deployments", "name: cf", nil)
			require.NoError(t, err)

			_, err = resp.RequireTask()

			var answerErr *boshapi.TaskAnswerError

			require.ErrorAs(t, err, &answerErr)
			assert.NotContains(t, answerErr.Body, secretToken[:8])
			assert.NotContains(t, err.Error(), secretToken[:8])
			assert.NotContains(t, fmt.Sprintf("%+v", err), secretToken[:8])
			assert.Contains(t, answerErr.Body, "[REDACTED]")
		})
	}
}

func TestEchoedBasicCredentialsAreHiddenInATaskAnswerError(t *testing.T) {
	t.Parallel()

	server, _ := countingServer(t, echoBasicHeaders(http.StatusOK, false))
	director := basicDirector(server.URL)

	resp, err := director.PostYAML(context.Background(), "/deployments", "name: cf", nil)
	require.NoError(t, err)

	_, err = resp.RequireTask()

	var answerErr *boshapi.TaskAnswerError

	require.ErrorAs(t, err, &answerErr)
	assert.NotContains(t, answerErr.Body, basicPassword)
	assert.NotContains(t, answerErr.Body, basicPayload)
	assert.NotContains(t, err.Error(), basicPassword)
}

// recordingLogger keeps the fields of every debug line.
type recordingLogger struct {
	mu    sync.Mutex
	lines []map[string]interface{}
}

func (l *recordingLogger) Debug(_ string, fields map[string]interface{}) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.lines = append(l.lines, fields)
}

func (*recordingLogger) Info(string, map[string]interface{})  {}
func (*recordingLogger) Warn(string, map[string]interface{})  {}
func (*recordingLogger) Error(string, map[string]interface{}) {}

func (l *recordingLogger) shown() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return fmt.Sprintf("%v", l.lines)
}

func TestEchoedCredentialsAreHiddenInTheDebugLog(t *testing.T) {
	t.Parallel()

	for name, run := range map[string]struct {
		handler func(http.ResponseWriter, *http.Request)
		client  func(url string, logger *recordingLogger) *boshhttp.Client
		secrets []string
	}{
		"bearer": {
			handler: echoHeaders(http.StatusOK, false),
			client: func(url string, logger *recordingLogger) *boshhttp.Client {
				return tokenDirector(url, auth.StaticToken(secretToken),
					boshhttp.WithLogger(logger), boshhttp.WithDebug(true))
			},
			secrets: []string{secretToken},
		},
		"basic": {
			handler: echoBasicHeaders(http.StatusOK, false),
			client: func(url string, logger *recordingLogger) *boshhttp.Client {
				return basicDirector(url, boshhttp.WithLogger(logger), boshhttp.WithDebug(true))
			},
			secrets: []string{basicPassword, basicPayload},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server, _ := countingServer(t, run.handler)
			logger := &recordingLogger{}

			_, err := run.client(server.URL, logger).Get(context.Background(), "/deployments", nil)
			require.NoError(t, err)

			shown := logger.shown()
			assert.Contains(t, shown, "body:", "the answer's body is logged")
			assert.Contains(t, shown, "Authorization: [REDACTED]", "the echoed credentials are hidden in it")

			for _, secret := range run.secrets {
				assert.NotContains(t, shown, secret)
			}
		})
	}
}
