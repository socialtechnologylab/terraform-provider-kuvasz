package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNormaliseEndpoint(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{name: "plain", in: "https://uptime.example.com", want: "https://uptime.example.com"},
		{name: "trailing slash", in: "https://uptime.example.com/", want: "https://uptime.example.com"},
		{name: "many trailing slashes", in: "https://uptime.example.com///", want: "https://uptime.example.com"},
		{name: "with api base path", in: "https://uptime.example.com/api/v2", want: "https://uptime.example.com"},
		{name: "with api base path and slash", in: "https://uptime.example.com/api/v2/", want: "https://uptime.example.com"},
		{name: "surrounding whitespace", in: "  https://uptime.example.com  ", want: "https://uptime.example.com"},
		{name: "http scheme", in: "http://uptime.example.com:8080", want: "http://uptime.example.com:8080"},
		{name: "subpath preserved", in: "https://example.com/kuvasz", want: "https://example.com/kuvasz"},
		{name: "empty", in: "", wantErr: true},
		{name: "whitespace only", in: "   ", wantErr: true},
		{name: "no scheme", in: "uptime.example.com", wantErr: true},
		{name: "wrong scheme", in: "ftp://uptime.example.com", wantErr: true},
		{name: "no host", in: "https://", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := NormaliseEndpoint(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("NormaliseEndpoint(%q) = %q, want error", tc.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("NormaliseEndpoint(%q) returned unexpected error: %v", tc.in, err)
			}
			if got != tc.want {
				t.Errorf("NormaliseEndpoint(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestPingURL(t *testing.T) {
	t.Parallel()

	c, err := New("https://uptime.example.com/", "key")
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	got := c.PingURL("11111111-2222-3333-4444-555555555555")
	want := "https://uptime.example.com/api/v2/push-monitors/heartbeats/11111111-2222-3333-4444-555555555555"
	if got != want {
		t.Errorf("PingURL = %q, want %q", got, want)
	}

	// A secret containing URL-significant characters must not break the path.
	if got := c.PingURL("a b/c?d"); got != "https://uptime.example.com/api/v2/push-monitors/heartbeats/a%20b%2Fc%3Fd" {
		t.Errorf("PingURL did not escape the secret: %q", got)
	}
}

// TestClientSendsAuthAndPath pins the wire contract: the API key travels in
// X-API-KEY and every path is prefixed with /api/v2.
func TestClientSendsAuthAndPath(t *testing.T) {
	t.Parallel()

	var gotPath, gotKey, gotMethod, gotContentType string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotKey, gotMethod = r.URL.Path, r.Header.Get("X-API-KEY"), r.Method
		gotContentType = r.Header.Get("Content-Type")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 7, "name": "example"})
	}))
	defer srv.Close()

	c, err := New(srv.URL, "secret-key")
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	got, err := c.CreateHTTPMonitor(context.Background(), HTTPMonitorWrite{Name: "example"})
	if err != nil {
		t.Fatalf("CreateHTTPMonitor: %v", err)
	}

	if gotPath != "/api/v2/http-monitors" {
		t.Errorf("path = %q, want /api/v2/http-monitors", gotPath)
	}
	if gotKey != "secret-key" {
		t.Errorf("X-API-KEY = %q, want secret-key", gotKey)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("method = %q, want POST", gotMethod)
	}
	if gotContentType != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", gotContentType)
	}
	if got.ID != 7 {
		t.Errorf("id = %d, want 7", got.ID)
	}
}

// TestDeleteTreatsNotFoundAsSuccess: the desired end state of a delete is
// "gone", so a resource that is already gone is not an error.
func TestDeleteTreatsNotFoundAsSuccess(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"There is no monitor with ID: 1"}`))
	}))
	defer srv.Close()

	c, err := New(srv.URL, "k")
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	if err := c.DeleteHTTPMonitor(context.Background(), 1); err != nil {
		t.Errorf("DeleteHTTPMonitor on a missing monitor returned %v, want nil", err)
	}
	if err := c.DeletePushMonitor(context.Background(), 1); err != nil {
		t.Errorf("DeletePushMonitor on a missing monitor returned %v, want nil", err)
	}
	if err := c.DeleteStatusPage(context.Background(), 1); err != nil {
		t.Errorf("DeleteStatusPage on a missing page returned %v, want nil", err)
	}
}

// TestGetSurfacesNotFound: reads must report 404 so the resource layer can drop
// the object from state instead of failing the run.
func TestGetSurfacesNotFound(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"There is no monitor with ID: 42"}`))
	}))
	defer srv.Close()

	c, err := New(srv.URL, "k")
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	_, err = c.GetHTTPMonitor(context.Background(), 42)
	if !IsNotFound(err) {
		t.Fatalf("IsNotFound(%v) = false, want true", err)
	}
}
