package client

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

// KindStatusPage is the human readable noun used in error messages.
const KindStatusPage = "status page"

// MonitorRefPattern is the shape of a status page monitor reference:
// "<type>:<name>", e.g. "http:My API" or "push:nightly-backup".
var MonitorRefPattern = regexp.MustCompile(`^(http|push|icmp):.+$`)

// SlugPattern mirrors the server side constraint on status page slugs.
var SlugPattern = regexp.MustCompile(`^[a-z0-9_-]{1,50}$`)

// StatusPageWrite is the payload for POST /status-pages (StatusPageCreateDto)
// and PATCH /status-pages/{id} (StatusPageUpdateDto).
//
// Monitors is a replace-set on PATCH: sending it replaces the whole collection,
// omitting it leaves the existing references untouched. The provider always
// sends it, because Terraform always knows the full desired state.
type StatusPageWrite struct {
	Title            string   `json:"title"`
	Slug             string   `json:"slug"`
	Public           bool     `json:"public"`
	CustomLogoURL    *string  `json:"customLogoUrl"`
	CustomFaviconURL *string  `json:"customFaviconUrl"`
	Monitors         []string `json:"monitors"`
}

// StatusPage is the read model (StatusPageDto).
type StatusPage struct {
	ID               int64    `json:"id"`
	Title            string   `json:"title"`
	Slug             string   `json:"slug"`
	Public           bool     `json:"public"`
	CustomLogoURL    *string  `json:"customLogoUrl"`
	CustomFaviconURL *string  `json:"customFaviconUrl"`
	Monitors         []string `json:"monitors"`
	CreatedAt        string   `json:"createdAt"`
	UpdatedAt        *string  `json:"updatedAt"`
}

// CreateStatusPage issues POST /api/v2/status-pages.
func (c *Client) CreateStatusPage(ctx context.Context, in StatusPageWrite) (*StatusPage, error) {
	var out StatusPage
	if err := c.do(ctx, http.MethodPost, "/status-pages", KindStatusPage, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetStatusPage issues GET /api/v2/status-pages/{id}.
func (c *Client) GetStatusPage(ctx context.Context, id int64) (*StatusPage, error) {
	var out StatusPage
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/status-pages/%d", id), KindStatusPage, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateStatusPage issues PATCH /api/v2/status-pages/{id}.
func (c *Client) UpdateStatusPage(ctx context.Context, id int64, in StatusPageWrite) (*StatusPage, error) {
	var out StatusPage
	if err := c.do(ctx, http.MethodPatch, fmt.Sprintf("/status-pages/%d", id), KindStatusPage, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteStatusPage issues DELETE /api/v2/status-pages/{id}. A 404 counts as
// success.
func (c *Client) DeleteStatusPage(ctx context.Context, id int64) error {
	err := c.do(ctx, http.MethodDelete, fmt.Sprintf("/status-pages/%d", id), KindStatusPage, nil, nil)
	if IsNotFound(err) {
		return nil
	}
	return err
}

// ListStatusPages issues GET /api/v2/status-pages.
func (c *Client) ListStatusPages(ctx context.Context) ([]StatusPage, error) {
	var out []StatusPage
	if err := c.do(ctx, http.MethodGet, "/status-pages", KindStatusPage, nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// MissingMonitorRefs returns the entries of desired that the API did not store.
//
// Kuvasz resolves the "<type>:<name>" references of a status page against the
// monitors it knows about and *silently drops the ones it cannot resolve*: a
// POST or PATCH naming a monitor that does not exist still succeeds, it just
// stores fewer references than were sent. Without this check that turns into
// a status page that is permanently missing a component and a Terraform plan
// that never converges, so the provider treats it as an error instead.
//
// The comparison is case sensitive and ignores ordering, which is deliberate:
// Kuvasz preserves the order it was given, but a reordering by the server
// should surface as ordinary drift, not as a "missing reference" error.
func MissingMonitorRefs(desired, returned []string) []string {
	if len(desired) == 0 {
		return nil
	}
	have := make(map[string]struct{}, len(returned))
	for _, r := range returned {
		have[r] = struct{}{}
	}
	var missing []string
	for _, d := range desired {
		if _, ok := have[d]; !ok {
			missing = append(missing, d)
		}
	}
	return missing
}

// MissingMonitorRefsError builds the diagnostic detail shown when references
// were dropped.
func MissingMonitorRefsError(missing []string) string {
	quoted := make([]string, 0, len(missing))
	for _, m := range missing {
		quoted = append(quoted, fmt.Sprintf("  - %q", m))
	}
	return fmt.Sprintf(
		"Kuvasz accepted the request but silently discarded %d monitor reference(s) that it could not resolve:\n\n%s\n\n"+
			"A reference is only resolvable when a monitor of that type with exactly that name already exists. "+
			"Check for typos and for case differences, and make sure the monitors are created before the status page "+
			"(reference them as `kuvasz_http_monitor.example.name` / `kuvasz_push_monitor.example.name` so Terraform "+
			"orders the operations for you).\n\n"+
			"The status page has been left in place with the references Kuvasz did accept; re-run once the missing "+
			"monitors exist.",
		len(missing), strings.Join(quoted, "\n"))
}
