package sdd_test

import (
	"reflect"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func TestSplitDecisions(t *testing.T) {
	tests := []struct {
		name string
		body string
		want []sdd.BodyPart
	}{
		{"no marker is one text part", "Plain text.\n\nMore.", []sdd.BodyPart{{Text: "Plain text.\n\nMore."}}},
		{"empty body has no parts", "", nil},
		{"marker alone on a line", "Before.\n\n[[decision:12]]\n\nAfter.", []sdd.BodyPart{
			{Text: "Before.\n\n"}, {Decision: 12}, {Text: "\nAfter."}}},
		{"marker as the whole body", "[[decision:7]]", []sdd.BodyPart{{Decision: 7}}},
		{"surrounding spaces are allowed", "  [[decision:3]]  \nx", []sdd.BodyPart{{Decision: 3}, {Text: "x"}}},
		{"marker with other text stays text", "See [[decision:12]] here.", []sdd.BodyPart{{Text: "See [[decision:12]] here."}}},
		{"marker in fenced code stays text", "```\n[[decision:12]]\n```", []sdd.BodyPart{{Text: "```\n[[decision:12]]\n```"}}},
		{"marker after a closed fence counts", "```\nx\n```\n[[decision:4]]", []sdd.BodyPart{{Text: "```\nx\n```\n"}, {Decision: 4}}},
		{"several markers", "[[decision:1]]\nmid\n[[decision:2]]", []sdd.BodyPart{{Decision: 1}, {Text: "mid\n"}, {Decision: 2}}},
		{"non numeric id stays text", "[[decision:x]]", []sdd.BodyPart{{Text: "[[decision:x]]"}}},
		{"zero id stays text", "[[decision:0]]", []sdd.BodyPart{{Text: "[[decision:0]]"}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := sdd.SplitDecisions(tc.body); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("SplitDecisions(%q) = %#v, want %#v", tc.body, got, tc.want)
			}
		})
	}
}

func TestDecisionMarker(t *testing.T) {
	if got := sdd.DecisionMarker(16); got != "[[decision:16]]" {
		t.Errorf("DecisionMarker = %q", got)
	}
}
