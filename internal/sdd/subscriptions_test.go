package sdd_test

import (
	"testing"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func TestWakeAgentOf(t *testing.T) {
	for _, tc := range []struct {
		name   string
		labels []string
		want   string
	}{
		{"no label uses the default", nil, "kagent/implementor"},
		{"label names another agent", []string{"x", "wake:acme/builder"}, "acme/builder"},
		{"first wake label wins", []string{"wake:none", "wake:acme/builder"}, ""},
		{"none means nobody", []string{"wake:none"}, ""},
		{"invalid label is ignored", []string{"wake:Bad Name", "wake:acme/builder"}, "acme/builder"},
		{"only invalid labels use the default", []string{"wake:Bad Name"}, "kagent/implementor"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := sdd.WakeAgentOf(tc.labels, "kagent/implementor"); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
	if got := sdd.WakeAgentOf(nil, ""); got != "" {
		t.Fatalf("empty default and no label: got %q", got)
	}
	if got := sdd.WakeAgentOf([]string{"wake:acme/builder"}, ""); got != "acme/builder" {
		t.Fatalf("label with empty default: got %q", got)
	}
}
