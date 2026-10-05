// Package redact hides secrets in text that an error or a log line shows.
package redact

import "net/url"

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
