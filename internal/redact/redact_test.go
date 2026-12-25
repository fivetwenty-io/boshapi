package redact_test

import (
	"net/url"
	"testing"

	"github.com/fivetwenty-io/boshapi/internal/redact"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestURLHidesThePassword(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		raw  string
		want string
	}{
		"no userinfo":   {raw: "https://uaa.example.com/oauth/token", want: "https://uaa.example.com/oauth/token"},
		"with password": {raw: "https://user:hunter2@uaa.example.com/oauth/token", want: "https://user:xxxxx@uaa.example.com/oauth/token"},
		"unparsable":    {raw: "://hunter2\x7f", want: "the configured token URL"},
		"empty":         {raw: "", want: ""},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, redact.URL(test.raw))
		})
	}
}

func TestDirectorShowsNoCredentials(t *testing.T) {
	t.Parallel()

	const standIn = "the configured director URL"

	tests := map[string]struct {
		raw  string
		want string
	}{
		"nothing to hide":              {raw: "https://bosh.example.com:25555", want: "https://bosh.example.com:25555"},
		"no scheme":                    {raw: "10.0.0.6:25555", want: "10.0.0.6:25555"},
		"user information":             {raw: "https://admin:hunter2@bosh.example.com:25555", want: "https://bosh.example.com:25555"},
		"a query and a fragment":       {raw: "https://bosh.example.com/a?token=hunter2#hunter2", want: "https://bosh.example.com/a"},
		"unparsable":                   {raw: "https://admin:hun%zzter2@bosh.example.com", want: standIn},
		"a slash in the password":      {raw: "https://admin:47/hunter2@bosh.example.com", want: standIn},
		"a question mark after digits": {raw: "https://admin:47?hunter2@bosh.example.com", want: standIn},
		"an email address as the name": {raw: "https://me@example.com:47/hunter2@bosh.example.com", want: standIn},
		"an at sign, then a query":     {raw: "https://admin:p@hunter2?x@bosh.example.com", want: standIn},
		"an at sign, then a fragment":  {raw: "https://admin:p@hunter2#x@bosh.example.com", want: standIn},
		"credentials with no scheme":   {raw: "admin:hunter2@bosh.example.com", want: standIn},
		"empty":                        {raw: "", want: ""},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, redact.Director(test.raw))
		})
	}
}

func TestParseFailureNeverRepeatsTheURL(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		raw  string
		want string
	}{
		"a port":                  {raw: "https://bosh.example.com:25x55", want: `invalid port ":25x55" after host`},
		"part of a password":      {raw: "https://admin:hunter2#x@bosh.example.com", want: "invalid port [REDACTED] after host"},
		"an escape in a password": {raw: "https://admin:hun%zzter2@bosh.example.com", want: "invalid URL escape [REDACTED]"},
		"no quote":                {raw: "://hunter2", want: "missing protocol scheme"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := url.Parse(test.raw)
			require.Error(t, err)
			assert.Equal(t, test.want, redact.ParseFailure(test.raw, err))
		})
	}
}

func TestBearerHidesTheTokenAndItsHeaderForm(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		text  string
		token string
		want  string
	}{
		"header form":       {text: "Authorization: Bearer abc.def", token: "abc.def", want: "Authorization: [REDACTED]"},
		"bare token":        {text: "token abc.def seen twice abc.def", token: "abc.def", want: "token [REDACTED] seen twice [REDACTED]"},
		"empty token":       {text: "Authorization: Bearer abc", token: "", want: "Authorization: Bearer abc"},
		"token not in text": {text: "nothing here", token: "abc.def", want: "nothing here"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, redact.Bearer(test.text, test.token))
		})
	}
}

func TestBasicHidesTheHeaderThePayloadAndThePassword(t *testing.T) {
	t.Parallel()

	// base64("admin:hunter2")
	const payload = "YWRtaW46aHVudGVyMg=="

	tests := map[string]struct {
		text     string
		user     string
		password string
		want     string
	}{
		"header form":  {text: "Authorization: Basic " + payload, user: "admin", password: "hunter2", want: "Authorization: [REDACTED]"},
		"bare payload": {text: "sent " + payload + " twice " + payload, user: "admin", password: "hunter2", want: "sent [REDACTED] twice [REDACTED]"},
		"raw password": {text: "password hunter2 rejected", user: "admin", password: "hunter2", want: "password [REDACTED] rejected"},
		"empty password": {
			text: "Authorization: Basic YWRtaW46", user: "admin", password: "",
			want: "Authorization: [REDACTED]",
		},
		"empty both":      {text: "Authorization: Basic abc", user: "", password: "", want: "Authorization: Basic abc"},
		"nothing in text": {text: "nothing here", user: "admin", password: "hunter2", want: "nothing here"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, redact.Basic(test.text, test.user, test.password))
		})
	}
}
