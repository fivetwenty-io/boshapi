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
