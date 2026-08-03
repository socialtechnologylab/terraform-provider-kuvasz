package client

import (
	"context"
	"fmt"
	"net/http"
)

// KindHTTPMonitor is the human readable noun used in error messages.
const KindHTTPMonitor = "HTTP monitor"

// HTTPMonitorWrite is the payload for both POST /http-monitors
// (HttpMonitorCreateDto) and PATCH /http-monitors/{id} (HttpMonitorUpdateDto).
//
// The provider always sends the complete desired state, which is why no field
// carries `omitempty`: PATCH treats an absent field as "leave unchanged" and an
// explicit null as "clear", and Terraform always knows the full intent.
type HTTPMonitorWrite struct {
	Name                         string            `json:"name"`
	URL                          string            `json:"url"`
	SensitiveURL                 bool              `json:"sensitiveUrl"`
	UptimeCheckInterval          int32             `json:"uptimeCheckInterval"`
	Enabled                      bool              `json:"enabled"`
	SSLCheckEnabled              bool              `json:"sslCheckEnabled"`
	RequestMethod                string            `json:"requestMethod"`
	LatencyHistoryEnabled        bool              `json:"latencyHistoryEnabled"`
	ForceNoCache                 bool              `json:"forceNoCache"`
	FollowRedirects              bool              `json:"followRedirects"`
	SSLExpiryThreshold           int32             `json:"sslExpiryThreshold"`
	FailureCountThreshold        int64             `json:"failureCountThreshold"`
	Integrations                 []string          `json:"integrations"`
	ExpectedStatusCodes          []int32           `json:"expectedStatusCodes"`
	ResponseTimeThresholdMillis  *int32            `json:"responseTimeThresholdMillis"`
	ExpectedKeyword              *string           `json:"expectedKeyword"`
	ExpectedKeywordCaseSensitive bool              `json:"expectedKeywordCaseSensitive"`
	ExpectedKeywordNegated       bool              `json:"expectedKeywordNegated"`
	RequestHeaders               map[string]string `json:"requestHeaders"`
	ExpectedHeaders              map[string]string `json:"expectedHeaders"`
	RequestBody                  *string           `json:"requestBody"`
}

// HTTPMonitor is the read model. It is the union of HttpMonitorDto (returned by
// POST/PATCH) and HttpMonitorDetailsDto (returned by GET); fields only present
// on the details variant are pointers so that both decode cleanly.
type HTTPMonitor struct {
	ID                           int64             `json:"id"`
	Name                         string            `json:"name"`
	URL                          string            `json:"url"`
	SensitiveURL                 bool              `json:"sensitiveUrl"`
	UptimeCheckInterval          int32             `json:"uptimeCheckInterval"`
	Enabled                      bool              `json:"enabled"`
	SSLCheckEnabled              bool              `json:"sslCheckEnabled"`
	RequestMethod                string            `json:"requestMethod"`
	LatencyHistoryEnabled        bool              `json:"latencyHistoryEnabled"`
	ForceNoCache                 bool              `json:"forceNoCache"`
	FollowRedirects              bool              `json:"followRedirects"`
	SSLExpiryThreshold           int32             `json:"sslExpiryThreshold"`
	FailureCountThreshold        int64             `json:"failureCountThreshold"`
	Integrations                 []string          `json:"integrations"`
	ExpectedStatusCodes          []int32           `json:"expectedStatusCodes"`
	ResponseTimeThresholdMillis  *int32            `json:"responseTimeThresholdMillis"`
	ExpectedKeyword              *string           `json:"expectedKeyword"`
	ExpectedKeywordCaseSensitive bool              `json:"expectedKeywordCaseSensitive"`
	ExpectedKeywordNegated       bool              `json:"expectedKeywordNegated"`
	RequestHeaders               map[string]string `json:"requestHeaders"`
	ExpectedHeaders              map[string]string `json:"expectedHeaders"`
	RequestBody                  *string           `json:"requestBody"`
	CreatedAt                    string            `json:"createdAt"`
	UpdatedAt                    *string           `json:"updatedAt"`

	// Only present on HttpMonitorDetailsDto (GET).
	UptimeStatus *string `json:"uptimeStatus"`
}

// CreateHTTPMonitor issues POST /api/v2/http-monitors.
func (c *Client) CreateHTTPMonitor(ctx context.Context, in HTTPMonitorWrite) (*HTTPMonitor, error) {
	var out HTTPMonitor
	if err := c.do(ctx, http.MethodPost, "/http-monitors", KindHTTPMonitor, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetHTTPMonitor issues GET /api/v2/http-monitors/{id}.
func (c *Client) GetHTTPMonitor(ctx context.Context, id int64) (*HTTPMonitor, error) {
	var out HTTPMonitor
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/http-monitors/%d", id), KindHTTPMonitor, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateHTTPMonitor issues PATCH /api/v2/http-monitors/{id} with the complete
// desired state.
func (c *Client) UpdateHTTPMonitor(ctx context.Context, id int64, in HTTPMonitorWrite) (*HTTPMonitor, error) {
	var out HTTPMonitor
	if err := c.do(ctx, http.MethodPatch, fmt.Sprintf("/http-monitors/%d", id), KindHTTPMonitor, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteHTTPMonitor issues DELETE /api/v2/http-monitors/{id}. A 404 is treated
// as success, since the desired end state is "gone".
func (c *Client) DeleteHTTPMonitor(ctx context.Context, id int64) error {
	err := c.do(ctx, http.MethodDelete, fmt.Sprintf("/http-monitors/%d", id), KindHTTPMonitor, nil, nil)
	if IsNotFound(err) {
		return nil
	}
	return err
}

// ListHTTPMonitors issues GET /api/v2/http-monitors.
func (c *Client) ListHTTPMonitors(ctx context.Context) ([]HTTPMonitor, error) {
	var out []HTTPMonitor
	if err := c.do(ctx, http.MethodGet, "/http-monitors", KindHTTPMonitor, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}
