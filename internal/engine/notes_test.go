package engine_test

import (
	"strings"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/engine"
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

func decisionOn(card int) sdd.DecisionInput {
	return sdd.DecisionInput{Question: "Which?", Options: []string{"a", "b"}, Recommended: 0, Chosen: -1, Card: card}
}

func cardBody(t *testing.T, e *engine.Engine, id int) string {
	t.Helper()
	body, found := "", false
	sdd.WalkCards(must(e.Outline(t.Context(), writer, "s", planKey)), func(_ int, n sdd.OutlineNode) {
		if n.ID == id {
			body, found = n.Body, true
		}
	})
	if !found {
		t.Fatalf("card %d not found", id)
	}
	return body
}

func TestDecisionCardAppendsMarker(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	ids := cardTree(t, e)
	prose := "Some prose."
	must(e.UpdateCard(ctx, writer, "s", ids["b"], sdd.CardPatch{Body: &prose}))
	d := must(e.AddDecision(ctx, writer, "s", decisionOn(ids["b"])))
	want := "Some prose.\n\n" + sdd.DecisionMarker(d.ID)
	if got := cardBody(t, e, ids["b"]); got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
	d2 := must(e.AddDecision(ctx, writer, "s", decisionOn(ids["c"])))
	if got := cardBody(t, e, ids["c"]); got != sdd.DecisionMarker(d2.ID) {
		t.Errorf("empty body became %q", got)
	}
}

func TestDecisionCardRefusals(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	ids := cardTree(t, e)
	must(e.CreateSpec(ctx, writer, sdd.SpecInput{Name: "o", Title: "Other"}))
	foreign := must(e.AddCard(ctx, writer, "o", sdd.CardInput{Kind: sdd.DocPlan, Title: "root"})).ID
	big := strings.Repeat("x", sdd.MaxBody-5)
	must(e.UpdateCard(ctx, writer, "s", ids["a"], sdd.CardPatch{Body: &big}))

	_, err := e.AddDecision(ctx, writer, "s", decisionOn(foreign))
	wantErr(t, err, sdd.ErrNotFound)
	_, err = e.AddDecision(ctx, writer, "s", decisionOn(9999))
	wantErr(t, err, sdd.ErrNotFound)
	_, err = e.AddDecision(ctx, writer, "s", decisionOn(ids["a"]))
	wantErr(t, err, sdd.ErrInvalid)
	in := decisionOn(-1)
	_, err = e.AddDecision(ctx, writer, "s", in)
	wantErr(t, err, sdd.ErrInvalid)
	if got := must(e.ListDecisions(ctx, writer, sdd.DecisionFilter{Spec: "s"})); len(got) != 0 {
		t.Errorf("refused calls stored decisions: %+v", got)
	}
	if got := cardBody(t, e, ids["a"]); got != big {
		t.Error("an oversized marker changed the card")
	}
	must(e.UpdateSpec(ctx, writer, "s", status(sdd.SpecArchived)))
	_, err = e.AddDecision(ctx, writer, "s", decisionOn(ids["b"]))
	wantErr(t, err, sdd.ErrConflict)
}
