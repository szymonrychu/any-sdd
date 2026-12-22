package sdd_test

import (
	"errors"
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

func TestSpecInputRefusesAWakeLabelThatIsNotNoneOrAnAgent(t *testing.T) {
	for _, tc := range []struct {
		label string
		ok    bool
	}{
		{"wake:none", true},
		{"wake:acme/builder", true},
		{"wake:", false},
		{"wake:None", false},
		{"wake:Bad Name", false},
		{"wake:builder", false},
		{"wakes:whatever", true},
	} {
		t.Run(tc.label, func(t *testing.T) {
			err := sdd.SpecInput{Name: "s", Title: "t", Labels: []string{"x", tc.label}}.Validate()
			if tc.ok && err != nil || !tc.ok && !errors.Is(err, sdd.ErrInvalid) {
				t.Fatalf("err = %v, ok = %v", err, tc.ok)
			}
		})
	}
}
