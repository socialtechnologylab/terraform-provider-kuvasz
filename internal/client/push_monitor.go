package client

import (
	"context"
	"fmt"
	"net/http"
)

// KindPushMonitor is the human readable noun used in error messages.
const KindPushMonitor = "push monitor"

// MinClientSecretLength is the minimum length the API accepts for a push
// monitor client secret. Enforcing it in the provider schema turns an apply
// time 400 into a plan time validation error.
const MinClientSecretLength = 36

// PushMonitorWrite is the payload for POST /push-monitors
// (PushMonitorCreateDto) and PATCH /push-monitors/{id} (PushMonitorUpdateDto).
//
// As with HTTP monitors the provider always sends the complete desired state,
// so no field is omitted.
type PushMonitorWrite struct {
	Name                  string   `json:"name"`
	HeartbeatInterval     int64    `json:"heartbeatInterval"`
	GracePeriod           int64    `json:"gracePeriod"`
	ClientSecret          string   `json:"clientSecret"`
	Enabled               bool     `json:"enabled"`
	FailureCountThreshold int64    `json:"failureCountThreshold"`
	Integrations          []string `json:"integrations"`
}

// PushMonitor is the read model, covering both PushMonitorDto (POST/PATCH) and
// PushMonitorDetailsDto (GET).
type PushMonitor struct {
	ID                    int64    `json:"id"`
	Name                  string   `json:"name"`
	HeartbeatInterval     int64    `json:"heartbeatInterval"`
	GracePeriod           int64    `json:"gracePeriod"`
	ClientSecret          string   `json:"clientSecret"`
	Enabled               bool     `json:"enabled"`
	FailureCountThreshold int64    `json:"failureCountThreshold"`
	Integrations          []string `json:"integrations"`
	CreatedAt             string   `json:"createdAt"`
	UpdatedAt             *string  `json:"updatedAt"`
	LastHeartbeat         *string  `json:"lastHeartbeat"`

	// Only present on PushMonitorDetailsDto (GET).
	UptimeStatus *string `json:"uptimeStatus"`
}

// CreatePushMonitor issues POST /api/v2/push-monitors.
func (c *Client) CreatePushMonitor(ctx context.Context, in PushMonitorWrite) (*PushMonitor, error) {
	var out PushMonitor
	if err := c.do(ctx, http.MethodPost, "/push-monitors", KindPushMonitor, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetPushMonitor issues GET /api/v2/push-monitors/{id}.
func (c *Client) GetPushMonitor(ctx context.Context, id int64) (*PushMonitor, error) {
	var out PushMonitor
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/push-monitors/%d", id), KindPushMonitor, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdatePushMonitor issues PATCH /api/v2/push-monitors/{id}.
func (c *Client) UpdatePushMonitor(ctx context.Context, id int64, in PushMonitorWrite) (*PushMonitor, error) {
	var out PushMonitor
	if err := c.do(ctx, http.MethodPatch, fmt.Sprintf("/push-monitors/%d", id), KindPushMonitor, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeletePushMonitor issues DELETE /api/v2/push-monitors/{id}. A 404 counts as
// success, since the desired end state is "gone".
func (c *Client) DeletePushMonitor(ctx context.Context, id int64) error {
	err := c.do(ctx, http.MethodDelete, fmt.Sprintf("/push-monitors/%d", id), KindPushMonitor, nil, nil)
	if IsNotFound(err) {
		return nil
	}
	return err
}

// ListPushMonitors issues GET /api/v2/push-monitors.
func (c *Client) ListPushMonitors(ctx context.Context) ([]PushMonitor, error) {
	var out []PushMonitor
	if err := c.do(ctx, http.MethodGet, "/push-monitors", KindPushMonitor, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}
