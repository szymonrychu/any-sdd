package engine_test

import (
	"testing"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func TestCommentsOnSpecAndTask(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	task := newTask(t, e, "s", "t", 0)
	must(e.AddComment(ctx, writer, "s", "spec note"))
	c := must(e.AddComment(ctx, writer, task.Ref().String(), "task note"))
	if c.Task == nil || *c.Task != task.Ref() || c.Spec != "s" || c.CreatedBy != writer.Subject {
		t.Errorf("comment = %+v", c)
	}
	if got := must(e.ListComments(ctx, writer, "s")); len(got) != 1 || got[0].Body != "spec note" {
		t.Errorf("spec comments = %+v", got)
	}
	if got := must(e.ListComments(ctx, writer, task.Ref().String())); len(got) != 1 || got[0].Body != "task note" {
		t.Errorf("task comments = %+v", got)
	}
	_, err := e.AddComment(ctx, writer, "s", "")
	wantErr(t, err, sdd.ErrInvalid)
	_, err = e.AddComment(ctx, writer, "T-999", "x")
	wantErr(t, err, sdd.ErrNotFound)
}

func TestDecisionLifecycle(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	task := newTask(t, e, "s", "t", 0)
	open := must(e.AddDecision(ctx, writer, task.Ref().String(), sdd.DecisionInput{
		Question: "Which kagent?", Options: []string{"v0.10.7", "v1.0.2"}, Recommended: 0, Chosen: -1}))
	if !open.Open() || open.DecidedAt != nil || *open.Task != task.Ref() {
		t.Errorf("open decision = %+v", open)
	}
	taken := must(e.AddDecision(ctx, writer, "s", sdd.DecisionInput{
		Question: "Path?", Options: []string{"via 1.36.8", "straight"}, Recommended: 0, Chosen: 1, Note: "imported"}))
	if taken.Open() || taken.DecidedBy != writer.Subject || taken.DecidedAt == nil {
		t.Errorf("imported decision = %+v", taken)
	}
	yes := true
	if got := must(e.ListDecisions(ctx, writer, sdd.DecisionFilter{Spec: "s", Open: &yes})); len(got) != 1 || got[0].ID != open.ID {
		t.Errorf("open decisions = %+v", got)
	}
	decided := must(e.Decide(ctx, writer, open.ID, 1, "substrate wanted"))
	if decided.Chosen != 1 || decided.Note != "substrate wanted" || decided.DecidedAt == nil {
		t.Errorf("decided = %+v", decided)
	}
	if got := must(e.ListDecisions(ctx, writer, sdd.DecisionFilter{Spec: "s", Open: &yes})); len(got) != 0 {
		t.Errorf("open after decide = %+v", got)
	}
	_, err := e.Decide(ctx, writer, open.ID, 5, "")
	wantErr(t, err, sdd.ErrInvalid)
	_, err = e.AddDecision(ctx, writer, "s", sdd.DecisionInput{Question: "q", Options: []string{"only"}, Recommended: -1, Chosen: -1})
	wantErr(t, err, sdd.ErrInvalid)
	hist := must(e.History(ctx, writer, sdd.HistoryFilter{Task: task.ID}))
	if last := hist[len(hist)-1]; last.Kind != sdd.EvDecision || last.Detail["chosen"] != "v1.0.2" {
		t.Errorf("history = %+v", hist)
	}
}
