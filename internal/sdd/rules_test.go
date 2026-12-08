package sdd

import (
	"errors"
	"strings"
	"testing"
)

func TestSpecTransition(t *testing.T) {
	allowed := map[[2]SpecStatus]bool{
		{SpecDraft, SpecReview}:        true,
		{SpecReview, SpecDraft}:        true,
		{SpecApproved, SpecInProgress}: true,
		{SpecInProgress, SpecDone}:     true,
		{SpecDone, SpecInProgress}:     true,
	}
	for _, from := range specStatuses {
		allowed[[2]SpecStatus{from, SpecArchived}] = from != SpecArchived
	}
	for _, from := range specStatuses {
		for _, to := range specStatuses {
			err := SpecTransition(from, to)
			if allowed[[2]SpecStatus{from, to}] {
				if err != nil {
					t.Errorf("%s -> %s: unexpected %v", from, to, err)
				}
			} else if !errors.Is(err, ErrConflict) {
				t.Errorf("%s -> %s: want ErrConflict, got %v", from, to, err)
			}
		}
	}
	if err := SpecTransition(SpecReview, SpecApproved); !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), "use approve") {
		t.Errorf("review->approved: %v", err)
	}
	if err := SpecTransition("bogus", SpecDraft); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown from: %v", err)
	}
	if err := SpecTransition(SpecDraft, "bogus"); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown to: %v", err)
	}
}

func TestTaskTransition(t *testing.T) {
	allowed := map[[2]TaskStatus]bool{
		{TaskTodo, TaskInProgress}:    true,
		{TaskTodo, TaskDropped}:       true,
		{TaskInProgress, TaskReview}:  true,
		{TaskInProgress, TaskTodo}:    true,
		{TaskInProgress, TaskDropped}: true,
		{TaskReview, TaskDone}:        true,
		{TaskReview, TaskInProgress}:  true,
		{TaskDone, TaskTodo}:          true,
		{TaskDropped, TaskTodo}:       true,
	}
	for _, from := range taskStatuses {
		for _, to := range taskStatuses {
			err := TaskTransition(from, to)
			if allowed[[2]TaskStatus{from, to}] {
				if err != nil {
					t.Errorf("%s -> %s: unexpected %v", from, to, err)
				}
			} else if !errors.Is(err, ErrConflict) {
				t.Errorf("%s -> %s: want ErrConflict, got %v", from, to, err)
			}
		}
	}
	if err := TaskTransition("bogus", TaskTodo); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown status: %v", err)
	}
}

func TestValidateInputs(t *testing.T) {
	long := func(n int) string { return strings.Repeat("a", n) }
	items := func(n int) []string { return make([]string, n) }
	fill := func(n int) []string {
		s := make([]string, n)
		for i := range s {
			s[i] = "x"
		}
		return s
	}
	ok := &ImplPlan{Goal: "g"}
	n1, n2 := Ref{NodeTask, 1}, Ref{NodeTask, 2}
	s1 := Ref{NodeSpec, 1}
	tests := []struct {
		name string
		err  error
		ok   bool
	}{
		{"spec ok", SpecInput{Name: "a-b1", Title: "t", Labels: []string{"x"}}.Validate(), true},
		{"spec name upper", SpecInput{Name: "A", Title: "t"}.Validate(), false},
		{"spec name leading dash", SpecInput{Name: "-a", Title: "t"}.Validate(), false},
		{"spec name 81", SpecInput{Name: long(81), Title: "t"}.Validate(), false},
		{"spec name 80", SpecInput{Name: long(80), Title: "t"}.Validate(), true},
		{"spec title empty", SpecInput{Name: "a"}.Validate(), false},
		{"spec title 201", SpecInput{Name: "a", Title: long(201)}.Validate(), false},
		{"spec 21 labels", SpecInput{Name: "a", Title: "t", Labels: fill(21)}.Validate(), false},
		{"spec empty label", SpecInput{Name: "a", Title: "t", Labels: items(1)}.Validate(), false},
		{"spec label 51", SpecInput{Name: "a", Title: "t", Labels: []string{long(51)}}.Validate(), false},
		{"doc plan ok", DocInput{Kind: DocPlan, Body: "b"}.Validate(), true},
		{"doc unknown kind", DocInput{Kind: "spec"}.Validate(), false},
		{"doc body too big", DocInput{Kind: DocPlan, Body: long(MaxBody + 1)}.Validate(), false},
		{"doc note 501", DocInput{Kind: DocPlan, Note: long(501)}.Validate(), false},
		{"doc research topic", DocInput{Kind: DocResearch, Topic: "t"}.Validate(), true},
		{"doc topic on plan", DocInput{Kind: DocPlan, Topic: "t"}.Validate(), false},
		{"doc topic 201", DocInput{Kind: DocResearch, Topic: long(201)}.Validate(), false},
		{"impl_plan missing", DocInput{Kind: DocImplPlan}.Validate(), false},
		{"impl_plan ok", DocInput{Kind: DocImplPlan, ImplPlan: ok}.Validate(), true},
		{"impl_plan on plan", DocInput{Kind: DocPlan, ImplPlan: ok}.Validate(), false},
		{"impl_plan goal empty", DocInput{Kind: DocImplPlan, ImplPlan: &ImplPlan{}}.Validate(), false},
		{"impl_plan goal 501", DocInput{Kind: DocImplPlan, ImplPlan: &ImplPlan{Goal: long(501)}}.Validate(), false},
		{"impl_plan arch 4001", DocInput{Kind: DocImplPlan, ImplPlan: &ImplPlan{Goal: "g", Architecture: long(4001)}}.Validate(), false},
		{"impl_plan stack 501", DocInput{Kind: DocImplPlan, ImplPlan: &ImplPlan{Goal: "g", TechStack: long(501)}}.Validate(), false},
		{"impl_plan 51 constraints", DocInput{Kind: DocImplPlan, ImplPlan: &ImplPlan{Goal: "g", Constraints: fill(51)}}.Validate(), false},
		{"impl_plan empty focus item", DocInput{Kind: DocImplPlan, ImplPlan: &ImplPlan{Goal: "g", ReviewFocus: items(1)}}.Validate(), false},
		{"impl_plan 50 items", DocInput{Kind: DocImplPlan, ImplPlan: &ImplPlan{Goal: "g", Constraints: fill(50), ReviewFocus: fill(50)}}.Validate(), true},
		{"task ok default kind", TaskInput{Title: "t"}.Validate(), true},
		{"task blocker", TaskInput{Title: "t", Kind: KindBlocker}.Validate(), true},
		{"task unknown kind", TaskInput{Title: "t", Kind: "epic"}.Validate(), false},
		{"task title empty", TaskInput{}.Validate(), false},
		{"task title 201", TaskInput{Title: long(201)}.Validate(), false},
		{"task body too big", TaskInput{Title: "t", Body: long(MaxBody + 1)}.Validate(), false},
		{"edge depends_on spec to task", Edge{s1, RelDependsOn, n1}.Validate(), true},
		{"edge part_of task task", Edge{n1, RelPartOf, n2}.Validate(), true},
		{"edge part_of spec", Edge{n1, RelPartOf, s1}.Validate(), false},
		{"edge unknown relation", Edge{n1, "blocks", n2}.Validate(), false},
		{"edge self", Edge{n1, RelDependsOn, n1}.Validate(), false},
		{"edge bad ref", Edge{Ref{}, RelDependsOn, n1}.Validate(), false},
	}
	for _, tc := range tests {
		if tc.ok && tc.err != nil {
			t.Errorf("%s: unexpected %v", tc.name, tc.err)
		}
		if !tc.ok && !errors.Is(tc.err, ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", tc.name, tc.err)
		}
	}
}
