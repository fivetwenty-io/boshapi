// Package redact hides secrets in text that an error or a log line shows.
package redact

import (
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
)

// unparsableURL stands in for a URL that cannot be parsed, because its text
// may hold a password that cannot be located.
const unparsableURL = "the configured token URL"

// URL returns raw with any password replaced, so that neither an error nor a
// log line repeats it.
func URL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return unparsableURL
	}

	return parsed.Redacted()
}

// unparsableDirector stands in for a director URL whose credentials cannot
// be told apart from the rest of its text.
const unparsableDirector = "the configured director URL"

// Director returns a director URL as errors and log lines show it, without
// the user information, the query, and the fragment, any of which can hold a
// secret. A URL that has an "@" outside its user information usually has a
// password with a character that should have been percent-encoded, so its
// text is not shown at all.
func Director(raw string) string {
	if !strings.ContainsAny(raw, "@?#") {
		return raw
	}

	parsed, err := url.Parse(raw)
	if err != nil || (parsed.User == nil && strings.Contains(raw, "@")) ||
		strings.Contains(parsed.RawQuery, "@") || strings.Contains(parsed.Fragment, "@") {
		return unparsableDirector
	}

	parsed.User = nil
	parsed.RawQuery, parsed.ForceQuery = "", false
	parsed.Fragment, parsed.RawFragment = "", ""

	shown := parsed.String()
	if strings.Contains(shown, "@") {
		return unparsableDirector
	}

	return shown
}

// ParseFailure returns the reason that parsing the URL raw failed with err.
// The *url.Error that net/url returns repeats the whole URL, so only the
// error inside it is used. That one quotes the piece it refused, which can be
// a piece of a password when raw has an "@", so the quote is then replaced.
func ParseFailure(raw string, err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}

	text := err.Error()
	if !strings.Contains(raw, "@") {
		return text
	}

	start, end := strings.Index(text, `"`), strings.LastIndex(text, `"`)
	if start < end {
		text = text[:start] + Hidden + text[end+1:]
	}

	return text
}

// Hidden is what replaces a secret in text.
const Hidden = "[REDACTED]"

// Bearer returns text with the bearer token, and its full "Bearer <token>"
// form, replaced by Hidden. A server that echoes the request headers repeats
// the whole Authorization value, so the longer form goes first and no
// "Bearer " is left dangling. An empty token is skipped, because it would
// match between every character.
func Bearer(text, token string) string {
	if token == "" {
		return text
	}

	text = strings.ReplaceAll(text, "Bearer "+token, Hidden)

	return strings.ReplaceAll(text, token, Hidden)
}

// Basic returns text with the HTTP Basic credentials replaced by Hidden. A
// server that echoes the request headers repeats the whole Authorization
// value, which holds the base64 of username:password, so Basic hides that
// value, its base64 payload, and the raw password. The longest form goes
// first, so no "Basic " is left dangling. A needle that is empty is skipped,
// because it would match between every character.
func Basic(text, username, password string) string {
	if username == "" && password == "" {
		return text
	}

	payload := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))

	for _, needle := range []string{"Basic " + payload, payload, password} {
		if needle != "" {
			text = strings.ReplaceAll(text, needle, Hidden)
		}
	}

	return text
}
