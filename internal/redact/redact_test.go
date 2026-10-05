package redact_test

import (
	"testing"

	"github.com/fivetwenty-io/boshapi/internal/redact"
	"github.com/stretchr/testify/assert"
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
