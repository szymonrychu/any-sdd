package sdd_test

import (
	"errors"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func dec(id, parent int64, parentOption, chosen int) sdd.Decision {
	return sdd.Decision{ID: id, Parent: parent, ParentOption: parentOption, Options: []string{"a", "b"}, OptionIDs: []int{1, 2}, Recommended: -1, Chosen: chosen}
}

func TestMarkLocked(t *testing.T) {
	retired := dec(1, 0, 0, 0)
	retired.Withdrawn = true
	answered := dec(1, 0, 0, -1)
	answered.Answer = "own"
	own := dec(2, 1, 1, -1)
	own.Answer = "kept"
	tests := []struct {
		name  string
		ds    []sdd.Decision
		state map[int64]string
	}{
		{"root unanswered locks every follow-up", []sdd.Decision{dec(1, 0, 0, -1), dec(2, 1, 1, -1), dec(3, 1, 2, -1)},
			map[int64]string{1: "open", 2: "locked", 3: "locked"}},
		{"choosing A unlocks only A follow-ups", []sdd.Decision{dec(1, 0, 0, 0), dec(2, 1, 1, -1), dec(3, 1, 2, -1)},
			map[int64]string{1: "decided", 2: "open", 3: "locked"}},
		{"switching to B locks A and keeps its answer", []sdd.Decision{dec(1, 0, 0, 1), own, dec(3, 1, 2, -1)},
			map[int64]string{1: "decided", 2: "locked", 3: "open"}},
		{"an own answer on the parent locks every follow-up", []sdd.Decision{answered, dec(2, 1, 1, -1), dec(3, 1, 2, -1)},
			map[int64]string{1: "decided", 2: "locked", 3: "locked"}},
		{"grandchild of a locked child is locked", []sdd.Decision{dec(1, 0, 0, 1), dec(2, 1, 1, 0), dec(3, 2, 1, -1)},
			map[int64]string{1: "decided", 2: "locked", 3: "locked"}},
		{"grandchild of an open branch is open", []sdd.Decision{dec(1, 0, 0, 0), dec(2, 1, 1, 0), dec(3, 2, 1, -1)},
			map[int64]string{1: "decided", 2: "decided", 3: "open"}},
		{"children of a retired parent are locked", []sdd.Decision{retired, dec(2, 1, 1, -1)},
			map[int64]string{1: "retired", 2: "locked"}},
		{"retired wins over locked", []sdd.Decision{dec(1, 0, 0, -1), func() sdd.Decision { d := dec(2, 1, 1, -1); d.ReplacedBy = 9; return d }()},
			map[int64]string{1: "open", 2: "retired"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sdd.MarkLocked(tc.ds)
			for _, d := range tc.ds {
				if d.State != tc.state[d.ID] || (d.State != "retired" && d.Locked != (d.State == "locked")) {
					t.Errorf("decision %d: state %q locked %v, want %q", d.ID, d.State, d.Locked, tc.state[d.ID])
				}
				if d.Open() != (d.State == "open") {
					t.Errorf("decision %d: Open() = %v in state %q", d.ID, d.Open(), d.State)
				}
			}
		})
	}
}

func TestDecisionInputParentValidation(t *testing.T) {
	base := sdd.DecisionInput{Question: "q", Options: []string{"a", "b"}, Recommended: -1, Chosen: -1}
	for _, tc := range []struct {
		name         string
		parent       int64
		parentOption int
		ok           bool
	}{
		{"none", 0, 0, true}, {"both", 3, 2, true}, {"parent only", 3, 0, false}, {"option only", 0, 2, false},
		{"negative parent", -1, 1, false}, {"negative option", 3, -1, false},
	} {
		in := base
		in.Parent, in.ParentOption = tc.parent, tc.parentOption
		if err := in.Validate(); (err == nil) != tc.ok || (err != nil && !errors.Is(err, sdd.ErrInvalid)) {
			t.Errorf("%s: err = %v", tc.name, err)
		}
	}
}

func TestDecideInputOptionsValidation(t *testing.T) {
	two := []sdd.OptionEdit{{ID: 1, Text: "a"}, {Text: "b"}}
	eleven := make([]sdd.OptionEdit, 11)
	for i := range eleven {
		eleven[i].Text = "x"
	}
	zero := 0
	for _, tc := range []struct {
		name string
		in   sdd.DecideInput
		ok   bool
	}{
		{"keep one add one", sdd.DecideInput{Options: two}, true},
		{"one option", sdd.DecideInput{Options: two[:1]}, false},
		{"eleven options", sdd.DecideInput{Options: eleven}, false},
		{"empty text", sdd.DecideInput{Options: []sdd.OptionEdit{{ID: 1, Text: "a"}, {ID: 2}}}, false},
		{"duplicate id", sdd.DecideInput{Options: []sdd.OptionEdit{{ID: 1, Text: "a"}, {ID: 1, Text: "b"}}}, false},
		{"negative id", sdd.DecideInput{Options: []sdd.OptionEdit{{ID: -1, Text: "a"}, {Text: "b"}}}, false},
		{"with another action", sdd.DecideInput{Options: two, Chosen: &zero}, false},
	} {
		if err := tc.in.Validate(); (err == nil) != tc.ok || (err != nil && !errors.Is(err, sdd.ErrInvalid)) {
			t.Errorf("%s: err = %v", tc.name, err)
		}
	}
}
