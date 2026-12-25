package boshapi_test

import (
	"context"
	"crypto/x509"
	"errors"
	"testing"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	authDirector = "https://bosh.example.com:25555"
	authTokenURL = "https://uaa.example.com:8443/oauth/token"
)

var errUnreachable = errors.New("dial tcp 10.0.0.9:8443: connect: connection refused")

func TestAuthErrorNamesTheStageAndTheLikelyCause(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		err  *boshapi.AuthError
		want []string
	}{
		"invalid client": {
			err: &boshapi.AuthError{
				Stage: boshapi.AuthStageToken, Director: authDirector, TokenURL: authTokenURL,
				StatusCode: 401, Code: "invalid_client", Description: "Bad credentials",
			},
			want: []string{authDirector, authTokenURL, "UAA answered HTTP 401 with invalid_client: Bad credentials",
				"did not accept the client credentials", "ClientSecret"},
		},
		"untrusted UAA certificate": {
			err: &boshapi.AuthError{
				Stage: boshapi.AuthStageToken, Director: authDirector, TokenURL: authTokenURL,
				Err: x509.UnknownAuthorityError{},
			},
			want: []string{"does not trust UAA's certificate", "CACert"},
		},
		"unreachable UAA": {
			err: &boshapi.AuthError{
				Stage: boshapi.AuthStageToken, Director: authDirector, TokenURL: authTokenURL, Err: errUnreachable,
			},
			want: []string{"connection refused", "likely causes", "invalid_client", "unreachable", authTokenURL + " answers"},
		},
		"the caller's deadline passed": {
			err: &boshapi.AuthError{
				Stage: boshapi.AuthStageToken, Director: authDirector, TokenURL: authTokenURL,
				ContextErr: context.DeadlineExceeded, Err: context.DeadlineExceeded,
			},
			want: []string{"context ended before authentication finished", "never sent", "longer deadline"},
		},
		"the caller canceled": {
			err: &boshapi.AuthError{
				Stage: boshapi.AuthStageDiscovery, Director: authDirector,
				ContextErr: context.Canceled, Err: context.Canceled,
			},
			want: []string{"context ended before authentication finished", "never sent", "what canceled the context"},
		},
		"UAA is too slow for the client's timeout": {
			err: &boshapi.AuthError{
				Stage: boshapi.AuthStageToken, Director: authDirector, TokenURL: authTokenURL, Err: context.DeadlineExceeded,
			},
			want: []string{"UAA did not answer within the client's own timeout", authTokenURL, "Config.HTTPTimeout"},
		},
		"the director is too slow for the client's timeout": {
			err: &boshapi.AuthError{
				Stage: boshapi.AuthStageDiscovery, Director: authDirector,
				Err: &boshapi.TransportError{Timeout: true, Err: errUnreachable},
			},
			want: []string{"The director did not answer within the client's own timeout", "Config.HTTPTimeout"},
		},
		"discovery unreachable": {
			err:  &boshapi.AuthError{Stage: boshapi.AuthStageDiscovery, Director: authDirector, Err: errUnreachable},
			want: []string{"could not read how BOSH director " + authDirector + " authenticates", "reachable", "CACert"},
		},
		"discovery with an unsupported type": {
			err: &boshapi.AuthError{
				Stage: boshapi.AuthStageDiscovery, Director: authDirector, Description: `type is "ldap"`,
			},
			want: []string{`type is "ldap"`, "user_authentication settings", "Config.Auth"},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			message := test.err.Error()
			for _, want := range test.want {
				assert.Contains(t, message, want)
			}
		})
	}
}

func TestAuthErrorBlamesUAAForAServerError(t *testing.T) {
	t.Parallel()

	for _, status := range []int{500, 502, 503, 504} {
		err := &boshapi.AuthError{
			Stage: boshapi.AuthStageToken, Director: authDirector, TokenURL: authTokenURL,
			StatusCode: status, Description: "upstream timed out",
		}
		message := err.Error()

		assert.Contains(t, message, "UAA itself is failing", status)
		assert.Contains(t, message, "health and logs", status)
		assert.Contains(t, message, authTokenURL, status)
		assert.NotContains(t, message, "wrong client ID", status)
	}

	// An invalid_client answer stays about the credentials, even from a 5xx.
	err := &boshapi.AuthError{Stage: boshapi.AuthStageToken, StatusCode: 500, Code: "invalid_client"}
	assert.Contains(t, err.Error(), "did not accept the client credentials")
}

func TestAuthErrorNeverRepeatsAPasswordInTheTokenURL(t *testing.T) {
	t.Parallel()

	err := &boshapi.AuthError{
		Stage:    boshapi.AuthStageToken,
		Director: authDirector,
		TokenURL: "https://user:hunter2-secret@uaa.example.com/oauth/token",
		Err:      errUnreachable,
	}

	assert.NotContains(t, err.Error(), "hunter2-secret")
	assert.Contains(t, err.Error(), "uaa.example.com/oauth/token")

	unparsable := &boshapi.AuthError{Stage: boshapi.AuthStageToken, TokenURL: "://hunter2-secret\x7f"}
	assert.NotContains(t, unparsable.Error(), "hunter2-secret")
	assert.Contains(t, unparsable.Error(), "the configured token URL")
}

func TestAuthErrorNeverShowsCredentialsInTheDirectorURL(t *testing.T) {
	t.Parallel()

	for _, stage := range []boshapi.AuthStage{boshapi.AuthStageDiscovery, boshapi.AuthStageToken} {
		err := &boshapi.AuthError{
			Stage: stage, Director: "https://admin:hunter2@bosh.example.com:25555", TokenURL: authTokenURL,
		}

		assert.Contains(t, err.Error(), authDirector)
		assert.NotContains(t, err.Error(), "admin")
		assert.NotContains(t, err.Error(), "hunter2")
	}
}

func TestAuthErrorUnwrapsToItsCause(t *testing.T) {
	t.Parallel()

	err := error(&boshapi.AuthError{Stage: boshapi.AuthStageToken, Err: errUnreachable})

	require.ErrorIs(t, err, errUnreachable)
	require.ErrorIs(t, &boshapi.AuthError{Err: boshapi.ErrNoUAAEndpoint}, boshapi.ErrNoUAAEndpoint)
}
