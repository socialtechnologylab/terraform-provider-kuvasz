package client

import (
	"net/http"
	"strings"
	"testing"
)

func TestAPIErrorClassification(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		err        APIError
		notFound   bool
		conflict   bool
		readOnly   bool
		unauth     bool
		validation bool
	}{
		{
			name:     "404 is not found",
			err:      APIError{StatusCode: http.StatusNotFound, Message: "There is no monitor with ID: 9"},
			notFound: true,
		},
		{
			name:     "409 is a conflict",
			err:      APIError{StatusCode: http.StatusConflict, Message: "There is already a monitor with the given name/client secret"},
			conflict: true,
		},
		{
			// The OpenAPI document only declares 400 for uniqueness violations,
			// so a 400 whose message reads like one is treated as a conflict.
			name:     "400 that reads like a uniqueness complaint is a conflict",
			err:      APIError{StatusCode: http.StatusBadRequest, Message: "There is already a status page with the given slug"},
			conflict: true,
		},
		{
			name:       "other 400 is a validation failure",
			err:        APIError{StatusCode: http.StatusBadRequest, Message: "clientSecret: Client secret must be at least 36 characters long"},
			validation: true,
		},
		{
			name:     "405 means the type is YAML managed",
			err:      APIError{StatusCode: http.StatusMethodNotAllowed, Message: "Status pages are in read-only mode"},
			readOnly: true,
		},
		{
			name:   "401 is an auth failure",
			err:    APIError{StatusCode: http.StatusUnauthorized, Message: "Unauthorized"},
			unauth: true,
		},
		{
			name:   "403 is an auth failure",
			err:    APIError{StatusCode: http.StatusForbidden},
			unauth: true,
		},
		{
			name: "500 is none of the special cases",
			err:  APIError{StatusCode: http.StatusInternalServerError},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := tc.err.IsNotFound(); got != tc.notFound {
				t.Errorf("IsNotFound = %v, want %v", got, tc.notFound)
			}
			if got := tc.err.IsConflict(); got != tc.conflict {
				t.Errorf("IsConflict = %v, want %v", got, tc.conflict)
			}
			if got := tc.err.IsReadOnly(); got != tc.readOnly {
				t.Errorf("IsReadOnly = %v, want %v", got, tc.readOnly)
			}
			if got := tc.err.IsUnauthorized(); got != tc.unauth {
				t.Errorf("IsUnauthorized = %v, want %v", got, tc.unauth)
			}
			if got := tc.err.IsValidation(); got != tc.validation {
				t.Errorf("IsValidation = %v, want %v", got, tc.validation)
			}
		})
	}
}

func TestAPIErrorDiagnostics(t *testing.T) {
	t.Parallel()

	t.Run("read-only tells the operator where to look", func(t *testing.T) {
		t.Parallel()
		e := &APIError{
			StatusCode:   http.StatusMethodNotAllowed,
			Method:       http.MethodPost,
			Path:         "/api/v2/status-pages",
			ResourceKind: KindStatusPage,
			Message:      "Status pages are in read-only mode",
		}
		if !strings.Contains(e.Summary(), "read-only") {
			t.Errorf("summary %q does not mention read-only", e.Summary())
		}
		if !strings.Contains(e.Detail(), "kuvasz.yml") {
			t.Errorf("detail does not point at kuvasz.yml: %q", e.Detail())
		}
	})

	t.Run("conflict suggests import", func(t *testing.T) {
		t.Parallel()
		e := &APIError{
			StatusCode:   http.StatusConflict,
			ResourceKind: KindHTTPMonitor,
			Message:      "There is already a monitor with the given name/client secret",
		}
		if got, want := e.Summary(), "Duplicate HTTP monitor"; got != want {
			t.Errorf("Summary = %q, want %q", got, want)
		}
		if !strings.Contains(e.Detail(), "terraform import") {
			t.Errorf("detail does not suggest import: %q", e.Detail())
		}
	})

	t.Run("unauthorized names the setting to check", func(t *testing.T) {
		t.Parallel()
		e := &APIError{StatusCode: http.StatusUnauthorized, ResourceKind: KindPushMonitor, Message: "Unauthorized"}
		if !strings.Contains(e.Detail(), "KUVASZ_API_KEY") {
			t.Errorf("detail does not mention KUVASZ_API_KEY: %q", e.Detail())
		}
	})

	t.Run("error string carries status, message and code", func(t *testing.T) {
		t.Parallel()
		e := &APIError{
			StatusCode: http.StatusBadRequest,
			Method:     http.MethodPatch,
			Path:       "/api/v2/http-monitors/3",
			Message:    "nope",
			ErrorCode:  "MONITOR_NAME_CANNOT_BE_CHANGED",
		}
		got := e.Error()
		for _, want := range []string{"PATCH", "/api/v2/http-monitors/3", "400", "nope", "MONITOR_NAME_CANNOT_BE_CHANGED"} {
			if !strings.Contains(got, want) {
				t.Errorf("Error() = %q, missing %q", got, want)
			}
		}
	})

	t.Run("falls back to the raw body when there is no message", func(t *testing.T) {
		t.Parallel()
		e := &APIError{StatusCode: http.StatusInternalServerError, Body: "upstream exploded"}
		if !strings.Contains(e.Error(), "upstream exploded") {
			t.Errorf("Error() = %q, want the raw body", e.Error())
		}
	})
}

func TestAsAPIError(t *testing.T) {
	t.Parallel()

	if _, ok := AsAPIError(nil); ok {
		t.Error("AsAPIError(nil) reported an API error")
	}
	if _, ok := AsAPIError(errString("plain")); ok {
		t.Error("AsAPIError on a non-API error reported an API error")
	}

	inner := &APIError{StatusCode: http.StatusNotFound}
	if got, ok := AsAPIError(inner); !ok || got != inner {
		t.Error("AsAPIError did not return the direct error")
	}

	wrapped := wrapErr{inner}
	got, ok := AsAPIError(wrapped)
	if !ok || got != inner {
		t.Error("AsAPIError did not unwrap")
	}
	if !IsNotFound(wrapped) {
		t.Error("IsNotFound did not see through the wrapper")
	}
}

type errString string

func (e errString) Error() string { return string(e) }

type wrapErr struct{ err error }

func (w wrapErr) Error() string { return "wrapped: " + w.err.Error() }
func (w wrapErr) Unwrap() error { return w.err }
