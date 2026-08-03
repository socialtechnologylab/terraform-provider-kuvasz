package client

import (
	"reflect"
	"strings"
	"testing"
)

// TestMissingMonitorRefs covers the behaviour that makes the whole check
// necessary: Kuvasz answers 201/200 while quietly storing fewer monitor
// references than it was sent.
func TestMissingMonitorRefs(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		desired  []string
		returned []string
		want     []string
	}{
		{
			name:     "everything stored",
			desired:  []string{"http:api", "push:backup"},
			returned: []string{"http:api", "push:backup"},
		},
		{
			name:     "one silently dropped",
			desired:  []string{"http:does-not-exist", "http:api"},
			returned: []string{"http:api"},
			want:     []string{"http:does-not-exist"},
		},
		{
			name:     "several dropped, reported in configuration order",
			desired:  []string{"http:ghost-a", "http:api", "push:ghost-b"},
			returned: []string{"http:api"},
			want:     []string{"http:ghost-a", "push:ghost-b"},
		},
		{
			name:     "reordering by the server is not a missing reference",
			desired:  []string{"http:a", "http:b"},
			returned: []string{"http:b", "http:a"},
		},
		{
			name:     "matching is case sensitive, as the API is",
			desired:  []string{"http:API"},
			returned: []string{"http:api"},
			want:     []string{"http:API"},
		},
		{
			name:     "empty desired never reports anything",
			desired:  nil,
			returned: []string{"http:leftover"},
		},
		{
			name:    "everything dropped",
			desired: []string{"http:a"},
			want:    []string{"http:a"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := MissingMonitorRefs(tc.desired, tc.returned)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("MissingMonitorRefs(%v, %v) = %v, want %v", tc.desired, tc.returned, got, tc.want)
			}
		})
	}
}

func TestMissingMonitorRefsError(t *testing.T) {
	t.Parallel()

	got := MissingMonitorRefsError([]string{"http:ghost", "push:phantom"})
	for _, want := range []string{`"http:ghost"`, `"push:phantom"`, "2 monitor reference"} {
		if !strings.Contains(got, want) {
			t.Errorf("message is missing %q:\n%s", want, got)
		}
	}
}

func TestMonitorRefPattern(t *testing.T) {
	t.Parallel()

	valid := []string{"http:api", "push:nightly-backup", "icmp:gateway", "http:Name With Spaces", "http:a:b"}
	for _, v := range valid {
		if !MonitorRefPattern.MatchString(v) {
			t.Errorf("%q should be a valid monitor reference", v)
		}
	}

	invalid := []string{"api", "http:", "", "smtp:thing", ":api"}
	for _, v := range invalid {
		if MonitorRefPattern.MatchString(v) {
			t.Errorf("%q should not be a valid monitor reference", v)
		}
	}
}

func TestSlugPattern(t *testing.T) {
	t.Parallel()

	valid := []string{"status", "my-page", "my_page", "a", "page1", strings.Repeat("a", 50)}
	for _, v := range valid {
		if !SlugPattern.MatchString(v) {
			t.Errorf("%q should be a valid slug", v)
		}
	}

	invalid := []string{"", "Uppercase", "with space", "with.dot", strings.Repeat("a", 51), "with/slash"}
	for _, v := range invalid {
		if SlugPattern.MatchString(v) {
			t.Errorf("%q should not be a valid slug", v)
		}
	}
}
