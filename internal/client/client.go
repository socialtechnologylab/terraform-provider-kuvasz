// Package client is a small, typed HTTP client for the Kuvasz Uptime API (v2).
//
// It intentionally exposes only the endpoints the Terraform provider needs:
// HTTP monitors, push monitors and status pages. Every request goes through
// do(), which is the single place that builds requests, sets authentication
// and maps non-2xx responses onto *APIError.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// APIBasePath is appended to the user supplied endpoint. Users configure
// https://uptime.example.com, not https://uptime.example.com/api/v2.
const APIBasePath = "/api/v2"

// Client talks to a Kuvasz instance.
type Client struct {
	// Endpoint is the normalised base URL without a trailing slash, e.g.
	// "https://uptime.example.com".
	Endpoint string

	apiKey string
	http   *http.Client
	// UserAgent is sent with every request.
	UserAgent string
}

// Option customises a Client.
type Option func(*Client)

// WithHTTPClient overrides the underlying *http.Client (used by unit tests).
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) { c.http = h }
}

// WithUserAgent sets the User-Agent header.
func WithUserAgent(ua string) Option {
	return func(c *Client) { c.UserAgent = ua }
}

// New builds a Client. The endpoint may be given with or without a trailing
// slash and with or without the /api/v2 suffix; both are normalised away.
func New(endpoint, apiKey string, opts ...Option) (*Client, error) {
	normalised, err := NormaliseEndpoint(endpoint)
	if err != nil {
		return nil, err
	}
	c := &Client{
		Endpoint:  normalised,
		apiKey:    apiKey,
		http:      &http.Client{Timeout: 60 * time.Second},
		UserAgent: "terraform-provider-kuvasz",
	}
	for _, o := range opts {
		o(c)
	}
	return c, nil
}

// NormaliseEndpoint strips trailing slashes and a trailing /api/v2 (people
// paste it out of habit), and validates that the result is an absolute http(s)
// URL.
func NormaliseEndpoint(endpoint string) (string, error) {
	trimmed := strings.TrimSpace(endpoint)
	if trimmed == "" {
		return "", fmt.Errorf("endpoint must not be empty")
	}
	trimmed = strings.TrimRight(trimmed, "/")
	trimmed = strings.TrimSuffix(trimmed, APIBasePath)
	trimmed = strings.TrimRight(trimmed, "/")

	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("endpoint %q is not a valid URL: %w", endpoint, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("endpoint %q must start with http:// or https://", endpoint)
	}
	if u.Host == "" {
		return "", fmt.Errorf("endpoint %q must include a host", endpoint)
	}
	return trimmed, nil
}

// PingURL returns the heartbeat URL for a push monitor client secret. It is
// derived rather than read back, because the API does not expose it.
func (c *Client) PingURL(clientSecret string) string {
	return c.Endpoint + APIBasePath + "/push-monitors/heartbeats/" + url.PathEscape(clientSecret)
}

// serviceError mirrors the ServiceError schema of the OpenAPI document.
type serviceError struct {
	Message   *string `json:"message"`
	ErrorCode *string `json:"errorCode"`
}

// do performs a request against path (relative to /api/v2), optionally sending
// body as JSON, and decodes a successful response into out (when non-nil).
//
// resourceKind is a human readable noun used to build error messages.
func (c *Client) do(ctx context.Context, method, path, resourceKind string, body any, out any) error {
	full := c.Endpoint + APIBasePath + path

	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encoding request body for %s %s: %w", method, path, err)
		}
		reader = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, full, reader)
	if err != nil {
		return fmt.Errorf("building request %s %s: %w", method, path, err)
	}
	req.Header.Set("X-API-KEY", c.apiKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.UserAgent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("reading response of %s %s: %w", method, path, err)
	}

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return newAPIError(method, path, resourceKind, resp.StatusCode, raw)
	}

	if out == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decoding response of %s %s: %w (body: %s)", method, path, err, truncate(string(raw), 512))
	}
	return nil
}

func newAPIError(method, path, resourceKind string, status int, raw []byte) *APIError {
	apiErr := &APIError{
		StatusCode:   status,
		Method:       method,
		Path:         APIBasePath + path,
		ResourceKind: resourceKind,
		Body:         truncate(string(raw), 2048),
	}
	var se serviceError
	if err := json.Unmarshal(raw, &se); err == nil {
		if se.Message != nil {
			apiErr.Message = *se.Message
		}
		if se.ErrorCode != nil {
			apiErr.ErrorCode = *se.ErrorCode
		}
	}
	return apiErr
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// AsAPIError extracts an *APIError from err, if there is one.
func AsAPIError(err error) (*APIError, bool) {
	var apiErr *APIError
	if err == nil {
		return nil, false
	}
	if e, ok := err.(*APIError); ok { //nolint:errorlint // direct type is the only wrapping we produce
		return e, true
	}
	if e, ok := unwrapAPIError(err); ok {
		apiErr = e
		return apiErr, true
	}
	return nil, false
}

func unwrapAPIError(err error) (*APIError, bool) {
	type unwrapper interface{ Unwrap() error }
	for err != nil {
		if e, ok := err.(*APIError); ok { //nolint:errorlint // see above
			return e, true
		}
		u, ok := err.(unwrapper)
		if !ok {
			return nil, false
		}
		err = u.Unwrap()
	}
	return nil, false
}

// IsNotFound is a convenience wrapper for the common drift-handling check.
func IsNotFound(err error) bool {
	if apiErr, ok := AsAPIError(err); ok {
		return apiErr.IsNotFound()
	}
	return false
}

// Ping sends a heartbeat for the given client secret. It is not used by the
// resources themselves, but is handy in acceptance tests and for operators.
func (c *Client) Ping(ctx context.Context, clientSecret string) error {
	return c.do(ctx, http.MethodPost, "/push-monitors/heartbeats/"+url.PathEscape(clientSecret), "push monitor", nil, nil)
}
