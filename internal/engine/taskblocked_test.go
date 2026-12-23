package engine_test

import (
	"slices"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func blockedIDs(t *testing.T, ts []sdd.Task) []sdd.TaskID {
	t.Helper()
	var ids []sdd.TaskID
	for _, k := range ts {
		ids = append(ids, k.ID)
	}
	return ids
}

func TestTaskWithAnOpenTaskDecisionIsBlockedUntilAnswered(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	a, b := newTask(t, e, "s", "a", 0), newTask(t, e, "s", "b", 0)
	d := must(e.AddDecision(ctx, writer, a.Ref().String(), sdd.DecisionInput{Question: "which?", Options: []string{"x", "y"}, Recommended: -1, Chosen: -1}))
	yes := true
	check := func(step string, want []sdd.TaskID, by []int64) {
		t.Helper()
		if got := blockedIDs(t, must(e.ListTasks(ctx, writer, sdd.TaskFilter{Blocked: &yes}))); !slices.Equal(got, want) {
			t.Errorf("%s: blocked tasks = %v, want %v", step, got, want)
		}
		got := must(e.GetTask(ctx, writer, a.ID))
		if got.Blocked != (len(want) > 0) || !slices.Equal(got.BlockedByDecisions, by) {
			t.Errorf("%s: GetTask = blocked %v by %v, want %v", step, got.Blocked, got.BlockedByDecisions, by)
		}
		sp := must(e.GetSpec(ctx, writer, "s")).Progress
		if len(sp.Blocked) != len(want) {
			t.Errorf("%s: spec progress blocked = %v, want %v", step, sp.Blocked, want)
		}
		for _, s := range must(e.ListSpecs(ctx, writer, sdd.SpecFilter{})) {
			if s.Progress == nil || len(s.Progress.Blocked) != len(want) {
				t.Errorf("%s: ListSpecs progress = %+v", step, s.Progress)
			}
		}
	}
	check("open", []sdd.TaskID{a.ID}, []int64{d.ID})
	if k := must(e.GetTask(ctx, writer, b.ID)); k.Blocked {
		t.Errorf("sibling task blocked: %+v", k)
	}
	must(choose(t, e, d.ID, 0))
	check("answered", nil, nil)
}

func TestWakeContextOpenTaskIsBlockedByItsDecision(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	a := newTask(t, e, "s", "a", 0)
	must(e.AddDecision(ctx, writer, a.Ref().String(), sdd.DecisionInput{Question: "which?", Options: []string{"x", "y"}, Recommended: -1, Chosen: -1}))
	evs := must(e.History(ctx, writer, sdd.HistoryFilter{Spec: "s", Limit: 1000}))
	wc := must(e.WakeContext(ctx, tenantA, "s", 0, evs[len(evs)-1].Seq))
	if len(wc.Open) != 1 || !wc.Open[0].Blocked {
		t.Fatalf("open tasks = %+v, want one blocked", wc.Open)
	}
}

func TestOnlyAnOpenTaskDecisionBlocks(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	a := newTask(t, e, "s", "a", 0)
	root := must(e.AddDecision(ctx, writer, a.Ref().String(), sdd.DecisionInput{Question: "root?", Options: []string{"x", "y"}, Recommended: -1, Chosen: 0}))
	locked := must(e.AddDecision(ctx, writer, a.Ref().String(), sdd.DecisionInput{Question: "later?", Options: []string{"x", "y"}, Recommended: -1, Chosen: -1, Parent: root.ID, ParentOption: 2}))
	spec := newDecision(t, e, "s", "spec level?")
	if got := must(e.GetTask(ctx, writer, a.ID)); got.Blocked || len(got.BlockedByDecisions) != 0 {
		t.Errorf("task with a decided root, locked %d and spec-level %d decisions = %+v", locked.ID, spec.ID, got)
	}
}
