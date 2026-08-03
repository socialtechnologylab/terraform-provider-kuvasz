package client

import (
	"fmt"
	"net/http"
	"strings"
)

// APIError is the typed error returned for every non-2xx response from the
// Kuvasz API. Callers should use the Is* helpers rather than comparing status
// codes directly.
type APIError struct {
	// StatusCode is the HTTP status code of the response.
	StatusCode int
	// Message is the `message` field of the Kuvasz ServiceError body, or the
	// raw body when it could not be decoded as a ServiceError.
	Message string
	// ErrorCode is the `errorCode` field of the Kuvasz ServiceError body, when
	// present (e.g. MONITOR_NAME_CANNOT_BE_CHANGED).
	ErrorCode string
	// Method and Path describe the request that failed.
	Method string
	Path   string
	// ResourceKind is a human readable name for the API collection involved
	// ("HTTP monitor", "push monitor", "status page"), used to build actionable
	// messages for read-only (405) responses.
	ResourceKind string
	// Body is the raw response body, retained for diagnostics.
	Body string
}

func (e *APIError) Error() string {
	msg := e.Message
	if msg == "" {
		msg = strings.TrimSpace(e.Body)
	}
	if msg == "" {
		msg = http.StatusText(e.StatusCode)
	}
	if e.ErrorCode != "" {
		return fmt.Sprintf("%s %s: HTTP %d: %s (errorCode=%s)", e.Method, e.Path, e.StatusCode, msg, e.ErrorCode)
	}
	return fmt.Sprintf("%s %s: HTTP %d: %s", e.Method, e.Path, e.StatusCode, msg)
}

// IsNotFound reports whether the API answered 404. Callers translate this into
// "remove the resource from Terraform state".
func (e *APIError) IsNotFound() bool { return e.StatusCode == http.StatusNotFound }

// IsConflict reports whether the request collided with an existing resource:
// a duplicate monitor name / client secret, or a duplicate status page slug.
//
// Kuvasz answers 409 for these, but the OpenAPI document only declares 400, so
// both are treated as conflicts when the message looks like a uniqueness
// complaint.
func (e *APIError) IsConflict() bool {
	if e.StatusCode == http.StatusConflict {
		return true
	}
	if e.StatusCode == http.StatusBadRequest {
		m := strings.ToLower(e.Message)
		return strings.Contains(m, "there is already")
	}
	return false
}

// IsReadOnly reports whether the resource type is managed by kuvasz.yml and is
// therefore not writable through the API. Kuvasz answers 405 in that case.
func (e *APIError) IsReadOnly() bool { return e.StatusCode == http.StatusMethodNotAllowed }

// IsUnauthorized reports whether the API key was rejected.
func (e *APIError) IsUnauthorized() bool {
	return e.StatusCode == http.StatusUnauthorized || e.StatusCode == http.StatusForbidden
}

// IsValidation reports whether the API rejected the payload (400 that is not a
// uniqueness conflict).
func (e *APIError) IsValidation() bool {
	return e.StatusCode == http.StatusBadRequest && !e.IsConflict()
}

// Summary returns a short, human oriented headline for the failure, suitable as
// a Terraform diagnostic summary.
func (e *APIError) Summary() string {
	kind := e.ResourceKind
	if kind == "" {
		kind = "resource"
	}
	switch {
	case e.IsReadOnly():
		return fmt.Sprintf("%s type is read-only (managed by kuvasz.yml)", capitalise(kind))
	case e.IsConflict():
		return fmt.Sprintf("Duplicate %s", kind)
	case e.IsUnauthorized():
		return "Kuvasz API authentication failed"
	case e.IsNotFound():
		return fmt.Sprintf("%s not found", capitalise(kind))
	case e.IsValidation():
		return fmt.Sprintf("Kuvasz rejected the %s configuration", kind)
	default:
		return fmt.Sprintf("Kuvasz API request failed (HTTP %d)", e.StatusCode)
	}
}

// Detail returns an actionable explanation for the failure.
func (e *APIError) Detail() string {
	kind := e.ResourceKind
	if kind == "" {
		kind = "resource"
	}
	switch {
	case e.IsReadOnly():
		return fmt.Sprintf(
			"The Kuvasz instance answered HTTP 405 for %s %s.\n\n"+
				"This means the %s type is loaded from the instance's kuvasz.yml and is read-only over the API, "+
				"so Terraform cannot create, update or delete it. Remove the %s section from kuvasz.yml on the "+
				"Kuvasz server (leaving it in settings-only mode) and restart Kuvasz, or stop managing these "+
				"resources with Terraform.\n\nAPI message: %s",
			e.Method, e.Path, kind, kind, e.messageOrBody())
	case e.IsConflict():
		return fmt.Sprintf(
			"Kuvasz already has a %s using one of the values that must be unique, so the request was rejected "+
				"with HTTP %d.\n\n"+
				"Monitor names must be unique within their own type (an HTTP monitor and a push monitor may share a "+
				"name), push monitor client secrets must be unique, and status page slugs must be unique.\n\n"+
				"Either pick a different value, or bring the existing object under Terraform management with "+
				"`terraform import`.\n\nAPI message: %s",
			kind, e.StatusCode, e.messageOrBody())
	case e.IsUnauthorized():
		return fmt.Sprintf(
			"The Kuvasz API rejected the credentials (HTTP %d) for %s %s.\n\n"+
				"Check the provider's `api_key` argument or the KUVASZ_API_KEY environment variable.\n\nAPI message: %s",
			e.StatusCode, e.Method, e.Path, e.messageOrBody())
	default:
		return fmt.Sprintf("%s %s returned HTTP %d.\n\nAPI message: %s", e.Method, e.Path, e.StatusCode, e.messageOrBody())
	}
}

// capitalise upper-cases the first letter of a resource kind for use at the
// start of a diagnostic summary. Kinds are ASCII nouns like "HTTP monitor".
func capitalise(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func (e *APIError) messageOrBody() string {
	if e.Message != "" {
		return e.Message
	}
	if b := strings.TrimSpace(e.Body); b != "" {
		return b
	}
	return http.StatusText(e.StatusCode)
}
