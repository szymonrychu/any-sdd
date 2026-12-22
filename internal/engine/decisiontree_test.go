package engine_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/engine"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func addUnder(t *testing.T, e *engine.Engine, ref string, parent int64, option int) (sdd.Decision, error) {
	t.Helper()
	return e.AddDecision(t.Context(), writer, ref, sdd.DecisionInput{Question: "follow-up?", Options: []string{"x", "y"}, Recommended: -1, Chosen: -1, Parent: parent, ParentOption: option})
}

func choose(t *testing.T, e *engine.Engine, id int64, i int) (sdd.Decision, error) {
	t.Helper()
	return e.Decide(t.Context(), writer, id, sdd.DecideInput{Chosen: &i})
}

func TestFollowUpIsLockedUntilItsOptionIsChosen(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	newTask(t, e, "s", "t", 0)
	root := newDecision(t, e, "s", "root?")
	a := must(addUnder(t, e, "s", root.ID, 1))
	b := must(addUnder(t, e, "s", root.ID, 2))
	if !a.Locked || a.State != "locked" || a.Open() || root.State != "open" {
		t.Fatalf("follow-up under an unanswered root = %+v", a)
	}
	if got := openIDs(t, e); !slices.Equal(got, []int64{root.ID}) {
		t.Errorf("open = %v, want only the root", got)
	}
	must(choose(t, e, root.ID, 0))
	if got := openIDs(t, e); !slices.Equal(got, []int64{a.ID}) {
		t.Errorf("open after choosing option 1 = %v, want only A", got)
	}
	must(e.Decide(ctx, writer, a.ID, sdd.DecideInput{Answer: "kept"}))
	must(choose(t, e, root.ID, 1))
	got := must(e.ListDecisions(ctx, writer, sdd.DecisionFilter{Spec: "s"}))
	states := map[int64]string{}
	for _, d := range got {
		states[d.ID] = d.State
	}
	if states[a.ID] != "locked" || states[b.ID] != "open" || got[1].Answer != "kept" {
		t.Errorf("after switching to B: states %v, A = %+v", states, got[1])
	}
	must(choose(t, e, root.ID, 0))
	if d := must(e.ListDecisions(ctx, writer, sdd.DecisionFilter{Spec: "s"}))[1]; d.State != "decided" || d.Answer != "kept" {
		t.Errorf("A after switching back = %+v", d)
	}
	no := false
	if got := must(e.ListDecisions(ctx, writer, sdd.DecisionFilter{Spec: "s", Open: &no})); len(got) != 3 {
		t.Errorf("not open = %d decisions, want the root, A and the locked B", len(got))
	}
}

func TestAddDecisionParentRules(t *testing.T) {
	e, _ := newEngine(t)
	task := newTask(t, e, "s", "t", 0)
	newTask(t, e, "other", "t", 0)
	root := newDecision(t, e, "s", "root?")
	foreign := newDecision(t, e, "other", "foreign?")
	gone := newDecision(t, e, "s", "gone?")
	must(e.Decide(t.Context(), writer, gone.ID, sdd.DecideInput{Withdraw: true}))
	for _, tc := range []struct {
		name   string
		ref    string
		parent int64
		option int
		want   error
	}{
		{"unknown parent", "s", 999, 1, sdd.ErrNotFound},
		{"parent of another spec", "s", foreign.ID, 1, sdd.ErrInvalid},
		{"retired parent", "s", gone.ID, 1, sdd.ErrConflict},
		{"option id the parent lacks", "s", root.ID, 3, sdd.ErrInvalid},
		{"parent without option", "s", root.ID, 0, sdd.ErrInvalid},
		{"task decision under a spec decision", task.Ref().String(), root.ID, 2, nil},
	} {
		d, err := addUnder(t, e, tc.ref, tc.parent, tc.option)
		if tc.want == nil && (err != nil || d.Parent != root.ID || d.ParentOption != 2 || d.State != "locked") {
			t.Errorf("%s: %+v, %v", tc.name, d, err)
		} else if tc.want != nil {
			wantErr(t, err, tc.want)
		}
	}
	child := must(addUnder(t, e, "s", root.ID, 1))
	grand := must(addUnder(t, e, "s", child.ID, 1))
	if got := byID(t, e)[grand.ID]; !got.Locked {
		t.Errorf("grandchild of a locked child is open: %+v", got)
	}
}

func byID(t *testing.T, e *engine.Engine) map[int64]sdd.Decision {
	t.Helper()
	m := map[int64]sdd.Decision{}
	for _, d := range must(e.ListDecisions(t.Context(), writer, sdd.DecisionFilter{Spec: "s"})) {
		m[d.ID] = d
	}
	return m
}

func TestChildrenOfARetiredParentStayLocked(t *testing.T) {
	e, _ := newEngine(t)
	newTask(t, e, "s", "t", 0)
	root := newDecision(t, e, "s", "root?")
	must(choose(t, e, root.ID, 0))
	child := must(addUnder(t, e, "s", root.ID, 1))
	newer := newDecision(t, e, "s", "newer?")
	must(e.Decide(t.Context(), writer, root.ID, sdd.DecideInput{ReplacedBy: newer.ID}))
	if got := byID(t, e)[child.ID]; got.State != "locked" {
		t.Errorf("child of a replaced parent = %+v", got)
	}
	_, err := e.AddDecision(t.Context(), writer, "s", sdd.DecisionInput{Question: "q", Options: []string{"a", "b"}, Recommended: -1, Chosen: -1, Parent: newer.ID, ParentOption: 1, Replaces: newer.ID})
	wantErr(t, err, sdd.ErrInvalid)
}

func TestLockedDecisionRefusesAnswersButAllowsCleanup(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	newTask(t, e, "s", "t", 0)
	root := newDecision(t, e, "s", "root?")
	child := must(addUnder(t, e, "s", root.ID, 2))
	zero := 0
	for _, in := range []sdd.DecideInput{{Chosen: &zero}, {Answer: "own"}, {Ask: "why?"}} {
		_, err := e.Decide(ctx, writer, child.ID, in)
		wantErr(t, err, sdd.ErrConflict)
		if !strings.Contains(err.Error(), "decision "+strconv.FormatInt(root.ID, 10)) || !strings.Contains(err.Error(), "option 2") {
			t.Errorf("error %q does not name the parent decision and option", err)
		}
	}
	must(e.Decide(ctx, writer, child.ID, sdd.DecideInput{Withdraw: true}))
	if got := byID(t, e)[child.ID]; got.State != "retired" {
		t.Errorf("withdrawn follow-up = %+v", got)
	}
	other := must(addUnder(t, e, "s", root.ID, 2))
	newer := newDecision(t, e, "s", "newer?")
	if got := must(e.Decide(ctx, writer, other.ID, sdd.DecideInput{ReplacedBy: newer.ID})); got.State != "retired" {
		t.Errorf("replaced follow-up = %+v", got)
	}
}

func approved(t *testing.T, e *engine.Engine, name string) {
	t.Helper()
	inReview(t, e, name)
	must(e.Approve(t.Context(), approver, name, sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))
}

func TestAnswersAreFrozenAfterApproval(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	inReview(t, e, "s")
	picked := must(e.AddDecision(ctx, writer, "s", sdd.DecisionInput{Question: "q", Options: []string{"a", "b"}, Recommended: -1, Chosen: -1}))
	answered := must(e.AddDecision(ctx, writer, "s", sdd.DecisionInput{Question: "q2", Options: []string{"a", "b"}, Recommended: -1, Chosen: -1}))
	must(choose(t, e, picked.ID, 0))
	must(e.Decide(ctx, writer, answered.ID, sdd.DecideInput{Answer: "own"}))
	must(choose(t, e, picked.ID, 1)) // review allows a re-pick
	must(e.Approve(ctx, approver, "s", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))
	late := newDecision(t, e, "s", "late?")

	_, err := choose(t, e, picked.ID, 0)
	wantErr(t, err, sdd.ErrConflict)
	if !strings.Contains(err.Error(), "frozen") {
		t.Errorf("error = %v", err)
	}
	_, err = e.Decide(ctx, writer, picked.ID, sdd.DecideInput{Answer: "other"})
	wantErr(t, err, sdd.ErrConflict)
	_, err = e.Decide(ctx, writer, answered.ID, sdd.DecideInput{Answer: "changed"})
	wantErr(t, err, sdd.ErrConflict)
	one := 1
	_, err = e.Decide(ctx, writer, answered.ID, sdd.DecideInput{Chosen: &one})
	wantErr(t, err, sdd.ErrConflict)
	must(choose(t, e, picked.ID, 1))                                         // the same option again is allowed
	must(e.Decide(ctx, writer, answered.ID, sdd.DecideInput{Answer: "own"})) // so is the same answer
	if d := must(choose(t, e, late.ID, 0)); d.State != "decided" {           // a first answer is allowed
		t.Errorf("first answer after approval = %+v", d)
	}
	// retiring a decided decision changes its answer too
	_, err = e.Decide(ctx, writer, picked.ID, sdd.DecideInput{Withdraw: true})
	wantErr(t, err, sdd.ErrConflict)
	_, err = e.Decide(ctx, writer, picked.ID, sdd.DecideInput{ReplacedBy: late.ID})
	wantErr(t, err, sdd.ErrConflict)
	_, err = e.AddDecision(ctx, writer, "s", sdd.DecisionInput{Question: "again?", Options: []string{"a", "b"}, Recommended: -1, Chosen: -1, Replaces: answered.ID})
	wantErr(t, err, sdd.ErrConflict)
	open := newDecision(t, e, "s", "still open?")
	must(e.Decide(ctx, writer, open.ID, sdd.DecideInput{Withdraw: true})) // an open one can still be withdrawn
}

func TestRetiringCannotLockABranchForGood(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	newTask(t, e, "s", "t", 0)
	root := newDecision(t, e, "s", "root?")
	must(choose(t, e, root.ID, 0))
	child := must(addUnder(t, e, "s", root.ID, 1))
	grand := must(addUnder(t, e, "s", child.ID, 1))
	_, err := e.Decide(ctx, writer, root.ID, sdd.DecideInput{ReplacedBy: grand.ID})
	wantErr(t, err, sdd.ErrInvalid)
	_, err = e.AddDecision(ctx, writer, "s", sdd.DecisionInput{Question: "q", Options: []string{"a", "b"}, Recommended: -1, Chosen: -1, Parent: child.ID, ParentOption: 1, Replaces: root.ID})
	wantErr(t, err, sdd.ErrInvalid)
	if got := byID(t, e)[root.ID]; got.Retired() {
		t.Errorf("root retired by a refused call: %+v", got)
	}
}

func edit(t *testing.T, e *engine.Engine, id int64, opts ...sdd.OptionEdit) (sdd.Decision, error) {
	t.Helper()
	return e.Decide(t.Context(), writer, id, sdd.DecideInput{Options: opts})
}

func TestOptionEditsKeepIDsAndRemapIndexes(t *testing.T) {
	e, path := newEngine(t)
	newTask(t, e, "s", "t", 0)
	d := must(e.AddDecision(t.Context(), writer, "s", sdd.DecisionInput{Question: "q", Options: []string{"a", "b", "c"}, Recommended: 2, Chosen: -1}))
	must(choose(t, e, d.ID, 1))
	got := must(edit(t, e, d.ID, sdd.OptionEdit{Text: "new"}, sdd.OptionEdit{ID: 2, Text: "b2"}, sdd.OptionEdit{ID: 3, Text: "c"}, sdd.OptionEdit{Text: "newer"}))
	if !slices.Equal(got.Options, []string{"new", "b2", "c", "newer"}) || !slices.Equal(got.OptionIDs, []int{4, 2, 3, 5}) || got.Chosen != 1 || got.Recommended != 2 || got.State != "decided" {
		t.Errorf("edited = %+v", got)
	}
	got = must(edit(t, e, d.ID, sdd.OptionEdit{ID: 2, Text: "b2"}, sdd.OptionEdit{ID: 4, Text: "new"}))
	if got.Recommended != -1 || got.Chosen != 0 || !slices.Equal(got.OptionIDs, []int{2, 4}) {
		t.Errorf("removed recommended = %+v", got)
	}
	_, err := edit(t, e, d.ID, sdd.OptionEdit{ID: 9, Text: "x"}, sdd.OptionEdit{ID: 2, Text: "b"})
	wantErr(t, err, sdd.ErrInvalid)
	_, err = edit(t, e, d.ID, sdd.OptionEdit{ID: 4, Text: "x"}, sdd.OptionEdit{Text: "y"})
	wantErr(t, err, sdd.ErrConflict) // drops the chosen option 2
	if ops := decisionOps(t, path); !strings.Contains(ops[len(ops)-1], `"op":"options_edited"`) {
		t.Errorf("last event = %q", ops[len(ops)-1])
	}
}

func TestOptionEditCannotDropAnOptionWithFollowUps(t *testing.T) {
	e, _ := newEngine(t)
	newTask(t, e, "s", "t", 0)
	root := newDecision(t, e, "s", "root?")
	child := must(addUnder(t, e, "s", root.ID, 2))
	_, err := edit(t, e, root.ID, sdd.OptionEdit{ID: 1, Text: "a"}, sdd.OptionEdit{Text: "c"})
	wantErr(t, err, sdd.ErrConflict)
	must(e.Decide(t.Context(), writer, child.ID, sdd.DecideInput{Withdraw: true}))
	must(edit(t, e, root.ID, sdd.OptionEdit{ID: 1, Text: "a"}, sdd.OptionEdit{Text: "c"}))
}

func TestOptionEditsFollowTheFreezeRule(t *testing.T) {
	e, _ := newEngine(t)
	approved(t, e, "s")
	open := newDecision(t, e, "s", "open?")
	decided := newDecision(t, e, "s", "decided?")
	must(choose(t, e, decided.ID, 0))
	gone := newDecision(t, e, "s", "gone?")
	must(e.Decide(t.Context(), writer, gone.ID, sdd.DecideInput{Withdraw: true}))
	two := []sdd.OptionEdit{{ID: 1, Text: "a2"}, {ID: 2, Text: "b"}}
	must(edit(t, e, open.ID, two...))
	_, err := edit(t, e, decided.ID, two...)
	wantErr(t, err, sdd.ErrConflict)
	_, err = edit(t, e, gone.ID, two...)
	wantErr(t, err, sdd.ErrConflict)
}

func TestAgentCannotAnswerALockedDecision(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	inReview(t, e, "s")
	task := must(e.CreateTask(ctx, writer, sdd.TaskInput{Spec: "s", Title: "t"}))
	agent := who(tenantA, "w", "ap")
	agent.Agent, agent.Session = "kagent/impl", "s1"
	must(e.UpdateTask(ctx, agent, task.ID, taskStatus(sdd.TaskInProgress)))
	root := newDecision(t, e, "s", "root?")
	child := must(addUnder(t, e, "s", root.ID, 1))
	zero := 0
	_, err := e.Decide(ctx, agent, child.ID, sdd.DecideInput{Chosen: &zero})
	wantErr(t, err, sdd.ErrConflict)
}

func TestImportedFollowUpUnderALockedBranchConflicts(t *testing.T) {
	e, _ := newEngine(t)
	newTask(t, e, "s", "t", 0)
	root := newDecision(t, e, "s", "root?")
	child := must(addUnder(t, e, "s", root.ID, 1))
	imported := func(parent int64, option int) error {
		_, err := e.AddDecision(t.Context(), writer, "s", sdd.DecisionInput{Question: "q", Options: []string{"a", "b"}, Recommended: -1, Chosen: 0, Parent: parent, ParentOption: option})
		return err
	}
	err := imported(root.ID, 1) // the root has nothing chosen
	wantErr(t, err, sdd.ErrConflict)
	if !strings.Contains(err.Error(), "decision "+strconv.FormatInt(root.ID, 10)) || !strings.Contains(err.Error(), "option 1") {
		t.Errorf("error %q does not name the parent decision and option", err)
	}
	wantErr(t, imported(child.ID, 1), sdd.ErrConflict) // the parent is locked itself
	must(choose(t, e, root.ID, 1))
	wantErr(t, imported(root.ID, 1), sdd.ErrConflict) // the root chose option 2
	if d := must(e.AddDecision(t.Context(), writer, "s", sdd.DecisionInput{Question: "q", Options: []string{"a", "b"}, Recommended: -1, Chosen: 0, Parent: root.ID, ParentOption: 2})); d.State != "decided" {
		t.Errorf("import under the chosen option = %+v", d)
	}
}

func TestAgentOptionEditsFollowTheAgentRules(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	inReview(t, e, "s")
	task := must(e.CreateTask(ctx, writer, sdd.TaskInput{Spec: "s", Title: "t"}))
	agent := who(tenantA, "w", "ap")
	agent.Agent, agent.Session = "kagent/impl", "s1"
	open := newDecision(t, e, "s", "open?")
	decided := newDecision(t, e, "s", "decided?")
	must(choose(t, e, decided.ID, 0))
	two := []sdd.OptionEdit{{ID: 1, Text: "a2"}, {ID: 2, Text: "b"}}
	_, err := e.Decide(ctx, agent, open.ID, sdd.DecideInput{Options: two})
	wantErr(t, err, sdd.ErrForbidden) // not an owner of the spec yet
	must(e.UpdateTask(ctx, agent, task.ID, taskStatus(sdd.TaskInProgress)))
	_, err = e.Decide(ctx, agent, decided.ID, sdd.DecideInput{Options: two})
	wantErr(t, err, sdd.ErrConflict)
	must(e.Decide(ctx, agent, open.ID, sdd.DecideInput{Options: two}))
	locked := must(addUnder(t, e, "s", open.ID, 1)) // never decided, so an owner may edit it
	must(e.Decide(ctx, agent, locked.ID, sdd.DecideInput{Options: two}))
}

func TestOptionEditKeepsTheNoteSentWithIt(t *testing.T) {
	e, _ := newEngine(t)
	newTask(t, e, "s", "t", 0)
	d := newDecision(t, e, "s", "q?")
	two := []sdd.OptionEdit{{ID: 1, Text: "a2"}, {ID: 2, Text: "b"}}
	if got := must(e.Decide(t.Context(), writer, d.ID, sdd.DecideInput{Options: two, Note: "why"})); got.Note != "why" {
		t.Errorf("note after an edit with a note = %q", got.Note)
	}
	if got := must(e.Decide(t.Context(), writer, d.ID, sdd.DecideInput{Options: two})); got.Note != "why" {
		t.Errorf("note after an edit without one = %q", got.Note)
	}
}

func TestOptionIDsAreNeverReusedWhileReferenced(t *testing.T) {
	e, _ := newEngine(t)
	newTask(t, e, "s", "t", 0)
	d := must(e.AddDecision(t.Context(), writer, "s", sdd.DecisionInput{Question: "q", Options: []string{"a", "b", "c"}, Recommended: -1, Chosen: -1}))
	old := must(addUnder(t, e, "s", d.ID, 3))
	must(e.Decide(t.Context(), writer, old.ID, sdd.DecideInput{Withdraw: true}))
	must(edit(t, e, d.ID, sdd.OptionEdit{ID: 1, Text: "a"}, sdd.OptionEdit{ID: 2, Text: "b"})) // drops id 3
	got := must(edit(t, e, d.ID, sdd.OptionEdit{ID: 1, Text: "a"}, sdd.OptionEdit{ID: 2, Text: "b"}, sdd.OptionEdit{Text: "new"}))
	if !slices.Equal(got.OptionIDs, []int{1, 2, 4}) {
		t.Errorf("option_ids = %v, want 3 (referenced by a withdrawn follow-up) not reused", got.OptionIDs)
	}
}
