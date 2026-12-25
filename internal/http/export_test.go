package http

import "net/http"

// StreamClient returns the HTTP client that sends long downloads.
func (c *Client) StreamClient() *http.Client {
	return c.streamClient.HTTPClient
}
