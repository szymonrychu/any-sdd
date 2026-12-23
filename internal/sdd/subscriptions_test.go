package sdd_test

import (
	"testing"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func TestWakeAgentOf(t *testing.T) {
	for _, tc := range []struct {
		name   string
		labels []string
		def    string
		want   string
	}{
		{"no label uses the default", nil, "kagent/implementor", "kagent/implementor"},
		{"label names another agent", []string{"x", "wake:acme/builder"}, "kagent/implementor", "acme/builder"},
		{"first wake label wins", []string{"wake:none", "wake:acme/builder"}, "kagent/implementor", ""},
		{"none means nobody", []string{"wake:none"}, "kagent/implementor", ""},
		{"a malformed first wake label resolves to nobody", []string{"wake:Bad", "wake:acme/builder"}, "kagent/implementor", ""},
		{"empty default and no label", nil, "", ""},
		{"label with an empty default", []string{"wake:acme/builder"}, "", "acme/builder"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := sdd.WakeAgentOf(tc.labels, tc.def); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
