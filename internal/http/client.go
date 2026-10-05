package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/fivetwenty-io/boshapi/internal/auth"
	"github.com/fivetwenty-io/boshapi/internal/constants"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/hashicorp/go-retryablehttp"
)

// Logger interface for HTTP client logging.
type Logger interface {
	Debug(msg string, fields map[string]interface{})
	Info(msg string, fields map[string]interface{})
	Warn(msg string, fields map[string]interface{})
	Error(msg string, fields map[string]interface{})
}

// Static errors.
var (
	ErrNoTokenManagerAvailable = errors.New("no token manager available")
	ErrTaskRedirect            = errors.New("task redirect")
)

// taskIDRegex extracts the task ID from a Location header like /tasks/123.
var taskIDRegex = regexp.MustCompile(`/tasks/(\d+)`)

// TaskRedirectResponse is returned when the API responds with 302 + Location: /tasks/{id}.
type TaskRedirectResponse struct {
	TaskID int
}

// Client wraps the HTTP client with retry logic and authentication.
type Client struct {
	baseURL      string
	httpClient   *retryablehttp.Client
	streamClient *http.Client
	tokenManager auth.TokenManager
	logger       Logger
	debug        bool
	userAgent    string
	contextID    string
	username     string
	password     string
}

// Option configures the HTTP client.
type Option func(*Client)

// WithLogger sets the logger for HTTP request/response logging.
func WithLogger(logger Logger) Option {
	return func(c *Client) { c.logger = logger }
}

// WithDebug enables verbose HTTP request/response logging.
func WithDebug(debug bool) Option {
	return func(c *Client) { c.debug = debug }
}

// WithUserAgent sets the User-Agent header value.
func WithUserAgent(userAgent string) Option {
	return func(c *Client) { c.userAgent = userAgent }
}

// WithContextID sets the X-Bosh-Context-Id header value for tracking related operations.
func WithContextID(contextID string) Option {
	return func(c *Client) { c.contextID = contextID }
}

// WithBasicAuth configures HTTP Basic Authentication credentials.
func WithBasicAuth(username, password string) Option {
	return func(c *Client) {
		c.username = username
		c.password = password
	}
}

// WithClients makes the client send requests through the given HTTP clients,
// so the director, discovery, and token requests share one TLS configuration.
func WithClients(clients *Clients) Option {
	return func(c *Client) {
		c.httpClient.HTTPClient = clients.JSON
		c.streamClient = clients.Stream
	}
}

// WithRetryConfig configures the retry behavior for transient failures.
func WithRetryConfig(retryMax int, retryWaitMin, retryWaitMax time.Duration) Option {
	return func(c *Client) {
		c.httpClient.RetryMax = retryMax
		c.httpClient.RetryWaitMin = retryWaitMin
		c.httpClient.RetryWaitMax = retryWaitMax
	}
}

// NewClient creates a new HTTP client with retry logic, authentication, and
// BOSH-specific response handling (task redirects, range requests, etc.).
func NewClient(baseURL string, tokenManager auth.TokenManager, opts ...Option) *Client {
	retryClient := retryablehttp.NewClient()
	// No retries unless WithRetryConfig asks for them.
	retryClient.RetryMax = 0
	retryClient.RetryWaitMin = constants.DefaultRetryWaitMin
	retryClient.RetryWaitMax = constants.DefaultRetryWaitMax
	retryClient.Logger = nil

	// Hand back the last response when retries run out. Without this,
	// go-retryablehttp drains it and returns a plain "giving up" error, so
	// the director's status and body never reach parseError.
	retryClient.ErrorHandler = retryablehttp.PassthroughErrorHandler

	// Don't follow redirects - we need to handle 302 task redirects manually.
	retryClient.HTTPClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	// Custom retry policy: retry on connection errors, 5xx, and 429.
	retryClient.CheckRetry = func(ctx context.Context, resp *http.Response, err error) (bool, error) {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if err != nil {
			return true, err
		}
		if resp.StatusCode == 0 || resp.StatusCode >= 500 {
			return true, nil
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			return true, nil
		}

		return false, nil
	}

	client := &Client{
		baseURL:      baseURL,
		httpClient:   retryClient,
		tokenManager: tokenManager,
		userAgent:    "boshapi-client-go/1.0.0",
	}

	for _, opt := range opts {
		opt(client)
	}

	return client
}

// StreamClient returns the HTTP client for long downloads. It shares the
// transport of the request client but has no whole-request timeout.
func (c *Client) StreamClient() *http.Client {
	return c.streamClient
}

// Do executes an HTTP request with authentication and retry logic.
func (c *Client) Do(ctx context.Context, req *Request) (*Response, error) {
	fullURL, err := c.buildURL(req.Path, req.Query)
	if err != nil {
		return nil, fmt.Errorf("building URL: %w", err)
	}

	bodyReader, err := c.prepareBody(req)
	if err != nil {
		return nil, err
	}

	httpReq, err := retryablehttp.NewRequestWithContext(ctx, req.Method, fullURL, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	err = c.setupHeaders(ctx, httpReq, req)
	if err != nil {
		return nil, err
	}

	response, err := c.executeRequest(httpReq)
	if err != nil {
		return nil, err
	}

	return c.handleResponse(ctx, response, req)
}

// Get performs a GET request.
func (c *Client) Get(ctx context.Context, path string, query url.Values) (*Response, error) {
	queryMap := urlValuesToMap(query)

	return c.Do(ctx, &Request{Method: http.MethodGet, Path: path, Query: queryMap})
}

// Post performs a POST request with JSON body.
func (c *Client) Post(ctx context.Context, path string, body interface{}) (*Response, error) {
	return c.Do(ctx, &Request{Method: http.MethodPost, Path: path, Body: body})
}

// PostWithQuery performs a POST with JSON body and query parameters.
func (c *Client) PostWithQuery(ctx context.Context, path string, body interface{}, query url.Values) (*Response, error) {
	queryMap := urlValuesToMap(query)

	return c.Do(ctx, &Request{Method: http.MethodPost, Path: path, Body: body, Query: queryMap})
}

// PostYAML performs a POST request with YAML body (Content-Type: text/yaml).
func (c *Client) PostYAML(ctx context.Context, path string, yamlBody string, query url.Values) (*Response, error) {
	queryMap := urlValuesToMap(query)

	return c.Do(ctx, &Request{
		Method:      http.MethodPost,
		Path:        path,
		RawBody:     []byte(yamlBody),
		ContentType: "text/yaml",
		Query:       queryMap,
	})
}

// PutYAML performs a PUT request with YAML body (Content-Type: text/yaml)
// and query parameters. An empty yamlBody sends a zero-length body, which
// the director treats as "use the stored manifest" on state-change routes.
func (c *Client) PutYAML(ctx context.Context, path string, yamlBody string, query url.Values) (*Response, error) {
	queryMap := urlValuesToMap(query)

	return c.Do(ctx, &Request{
		Method:      http.MethodPut,
		Path:        path,
		RawBody:     []byte(yamlBody),
		ContentType: "text/yaml",
		Query:       queryMap,
	})
}

// Put performs a PUT request.
func (c *Client) Put(ctx context.Context, path string, body interface{}) (*Response, error) {
	return c.Do(ctx, &Request{Method: http.MethodPut, Path: path, Body: body})
}

// PutWithQuery performs a PUT request with query parameters.
func (c *Client) PutWithQuery(ctx context.Context, path string, body interface{}, query url.Values) (*Response, error) {
	queryMap := urlValuesToMap(query)

	return c.Do(ctx, &Request{Method: http.MethodPut, Path: path, Body: body, Query: queryMap})
}

// Delete performs a DELETE request.
func (c *Client) Delete(ctx context.Context, path string) (*Response, error) {
	return c.Do(ctx, &Request{Method: http.MethodDelete, Path: path})
}

// DeleteWithQuery performs a DELETE request with query parameters.
func (c *Client) DeleteWithQuery(ctx context.Context, path string, query url.Values) (*Response, error) {
	queryMap := urlValuesToMap(query)

	return c.Do(ctx, &Request{Method: http.MethodDelete, Path: path, Query: queryMap})
}

// GetWithRange performs a GET with Range header for task output streaming.
func (c *Client) GetWithRange(ctx context.Context, path string, query url.Values, rangeStart, rangeEnd int64) (*Response, error) {
	queryMap := urlValuesToMap(query)
	headers := map[string]string{
		"Range": fmt.Sprintf("bytes=%d-%d", rangeStart, rangeEnd),
	}

	return c.Do(ctx, &Request{Method: http.MethodGet, Path: path, Query: queryMap, Headers: headers})
}

// GetAuthToken returns the current auth token.
func (c *Client) GetAuthToken(ctx context.Context) (string, error) {
	if c.tokenManager == nil {
		return "", ErrNoTokenManagerAvailable
	}
	token, err := c.tokenManager.GetToken(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to get token: %w", err)
	}

	return token, nil
}

// prepareBody marshals the request body.
func (c *Client) prepareBody(req *Request) (io.Reader, error) {
	if req.RawBody != nil {
		return bytes.NewReader(req.RawBody), nil
	}
	if req.Body == nil {
		return nil, nil
	}
	bodyBytes, err := json.Marshal(req.Body)
	if err != nil {
		return nil, fmt.Errorf("marshaling request body: %w", err)
	}

	return bytes.NewReader(bodyBytes), nil
}

// setupHeaders configures authentication and standard headers.
func (c *Client) setupHeaders(ctx context.Context, httpReq *retryablehttp.Request, req *Request) error {
	// Add authentication.
	if c.tokenManager != nil {
		token, err := c.tokenManager.GetToken(ctx)
		if err != nil {
			return fmt.Errorf("getting auth token: %w", err)
		}
		httpReq.Header.Set("Authorization", "Bearer "+token)
	} else if c.username != "" {
		httpReq.SetBasicAuth(c.username, c.password)
	}

	// Set standard headers.
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("User-Agent", c.userAgent)

	// Set content type.
	if req.ContentType != "" {
		httpReq.Header.Set("Content-Type", req.ContentType)
	} else if req.Body != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}

	// Set BOSH context ID.
	if c.contextID != "" {
		httpReq.Header.Set("X-Bosh-Context-Id", c.contextID)
	}

	// Add custom headers.
	for key, value := range req.Headers {
		httpReq.Header.Set(key, value)
	}

	return nil
}

// executeRequest performs the actual HTTP request.
func (c *Client) executeRequest(httpReq *retryablehttp.Request) (*Response, error) {
	if c.debug && c.logger != nil {
		c.logRequest(httpReq)
	}

	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("executing request: %w", err)
	}

	defer func() {
		err := httpResp.Body.Close()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to close response body: %v\n", err)
		}
	}()

	respBody, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response body: %w", err)
	}

	response := &Response{
		StatusCode: httpResp.StatusCode,
		Body:       respBody,
		Headers:    httpResp.Header,
	}

	if c.debug && c.logger != nil {
		c.logResponse(response)
	}

	return response, nil
}

// handleResponse processes the response, handling redirects and errors.
func (c *Client) handleResponse(ctx context.Context, response *Response, req *Request) (*Response, error) {
	// Handle 302 task redirect.
	if response.StatusCode == http.StatusFound {
		taskResp, handled, err := c.followTaskRedirect(ctx, response)
		if handled {
			return taskResp, err
		}
	}

	// Handle success.
	if response.StatusCode < constants.HTTPStatusBadRequest {
		return response, nil
	}

	// Handle auth errors with retry.
	if response.StatusCode == http.StatusUnauthorized && c.tokenManager != nil && !req.isRetry {
		err := c.tokenManager.RefreshToken(ctx)
		if err == nil {
			retryReq := *req
			retryReq.isRetry = true

			return c.Do(ctx, &retryReq)
		}
	}

	return response, c.parseError(response, req)
}

// taskIDRegexMatchCount is the expected number of taskIDRegex submatches:
// the full match plus the captured task ID.
const taskIDRegexMatchCount = 2

// followTaskRedirect fetches the task referenced by a 302 Location header.
// handled reports whether the Location header matched a task redirect;
// when it does not, the caller falls through to normal status-code
// handling using the original response.
func (c *Client) followTaskRedirect(ctx context.Context, response *Response) (*Response, bool, error) {
	location := response.Headers.Get("Location")
	if location == "" {
		return nil, false, nil
	}

	matches := taskIDRegex.FindStringSubmatch(location)
	if len(matches) < taskIDRegexMatchCount {
		return nil, false, nil
	}

	taskID, err := strconv.Atoi(matches[1])
	if err == nil {
		// Fetch the task details.
		taskResp, getErr := c.Get(ctx, "/tasks/"+strconv.Itoa(taskID), nil)
		if getErr != nil {
			return nil, true, fmt.Errorf("fetching redirected task %d: %w", taskID, getErr)
		}

		return taskResp, true, nil
	}

	return nil, false, nil
}

// buildURL constructs the full URL.
func (c *Client) buildURL(path string, query map[string]string) (string, error) {
	parsedURL, err := url.Parse(c.baseURL)
	if err != nil {
		return "", fmt.Errorf("failed to parse base URL: %w", err)
	}

	ref, err := url.Parse(path)
	if err != nil {
		return "", fmt.Errorf("failed to parse request path: %w", err)
	}

	parsedURL.Path, parsedURL.RawPath = ref.Path, ref.RawPath

	if len(query) > 0 {
		q := parsedURL.Query()
		for k, v := range query {
			q.Set(k, v)
		}
		parsedURL.RawQuery = q.Encode()
	}

	return parsedURL.String(), nil
}

// maxErrorDescription is the most of a non-JSON error body that an APIError
// keeps, so a director fronted by a proxy cannot flood an error message with
// an HTML page.
const maxErrorDescription = 1024

// parseError builds an APIError from an error response. The director's JSON
// error shape is {"code": int, "description": string}. Any other body becomes
// the description, trimmed and cut to maxErrorDescription bytes.
func (c *Client) parseError(resp *Response, req *Request) error {
	apiErr := &boshapi.APIError{
		StatusCode: resp.StatusCode,
		Method:     req.Method,
		Path:       req.Path,
	}

	var body struct {
		Code        int    `json:"code"`
		Description string `json:"description"`
	}

	err := json.Unmarshal(resp.Body, &body)
	if err == nil && (body.Code != 0 || body.Description != "") {
		apiErr.Code = body.Code
		apiErr.Description = body.Description

		return apiErr
	}

	text := strings.TrimSpace(string(resp.Body))
	if len(text) > maxErrorDescription {
		text = strings.ToValidUTF8(text[:maxErrorDescription], "")
	}

	apiErr.Description = text

	return apiErr
}

// logRequest logs HTTP request details.
func (c *Client) logRequest(req *retryablehttp.Request) {
	fields := map[string]interface{}{
		"method": req.Method,
		"url":    req.URL.String(),
	}

	headers := make(map[string]string)
	for key, values := range req.Header {
		if key != "Authorization" {
			headers[key] = values[0]
		} else {
			headers[key] = "[REDACTED]"
		}
	}
	fields["headers"] = headers

	c.logger.Debug("HTTP Request", fields)
}

// logResponse logs HTTP response details.
func (c *Client) logResponse(resp *Response) {
	fields := map[string]interface{}{
		"status_code": resp.StatusCode,
		"body_size":   len(resp.Body),
	}

	headers := make(map[string]string)
	for key, values := range resp.Headers {
		headers[key] = values[0]
	}
	fields["headers"] = headers

	if len(resp.Body) > 0 && len(resp.Body) < 1000 {
		fields["body"] = string(resp.Body)
	}

	c.logger.Debug("HTTP Response", fields)
}

// urlValuesToMap converts url.Values to a simple map (takes first value per key).
func urlValuesToMap(values url.Values) map[string]string {
	if values == nil {
		return nil
	}
	result := make(map[string]string, len(values))
	for k, v := range values {
		if len(v) > 0 {
			result[k] = v[0]
		}
	}

	return result
}
