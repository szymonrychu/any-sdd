package engine_test

import (
	"testing"

	"github.com/szymonrychu/any-sdd/internal/engine"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func agentOf(agent, session string) sdd.Principal {
	p := writer
	p.Agent, p.Session = agent, session
	return p
}

func lastSeq(t *testing.T, e *engine.Engine, spec string) int64 {
	t.Helper()
	evs := must(e.History(t.Context(), writer, sdd.HistoryFilter{Spec: spec, Limit: 1000}))
	return evs[len(evs)-1].Seq
}

func TestSubscribeStartsAfterTheSpecsLastEvent(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	newTask(t, e, "s", "a", 0)
	sub := must(e.Subscribe(ctx, agentOf("kagent/x", "s1"), sdd.SubscribeInput{Spec: "s"}))
	if sub.Cursor != lastSeq(t, e, "s") || sub.State != sdd.SubActive || sub.Level != sdd.LevelWork || sub.Agent != "kagent/x" || sub.Session != "s1" || sub.Spec != "s" {
		t.Fatalf("subscription = %+v", sub)
	}
}

func TestSubscribeReusesTheSubscriptionAndResetsIt(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	newTask(t, e, "s", "a", 0)
	first := must(e.Subscribe(ctx, agentOf("kagent/x", "s1"), sdd.SubscribeInput{Spec: "s"}))
	newTask(t, e, "s", "b", 0)
	engine.MarkFailed(t, e, first.ID, "boom")
	again := must(e.Subscribe(ctx, agentOf("kagent/x", "s2"), sdd.SubscribeInput{Spec: "s"}))
	if again.ID != first.ID || again.Cursor != first.Cursor || again.Session != "s2" || again.State != sdd.SubActive || again.LastError != "" {
		t.Fatalf("again = %+v, first = %+v", again, first)
	}
	if list := must(e.ListSubscriptions(ctx, writer, "s")); len(list) != 1 {
		t.Fatalf("list = %+v", list)
	}
}

func TestSubscribeRefusesAnotherAgentAndUnprivilegedCallers(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	newTask(t, e, "s", "a", 0)
	_, err := e.Subscribe(ctx, agentOf("kagent/x", "s1"), sdd.SubscribeInput{Spec: "s", Agent: "kagent/y"})
	wantErr(t, err, sdd.ErrForbidden)
	_, err = e.Subscribe(ctx, writer, sdd.SubscribeInput{Spec: "s", Agent: "kagent/y"})
	wantErr(t, err, sdd.ErrForbidden)
	got := must(e.Subscribe(ctx, approver, sdd.SubscribeInput{Spec: "s", Agent: "kagent/y"}))
	if got.Agent != "kagent/y" || got.Session != "" {
		t.Fatalf("subscription = %+v", got)
	}
	_, err = e.Subscribe(ctx, approver, sdd.SubscribeInput{Spec: "s"})
	wantErr(t, err, sdd.ErrInvalid)
}

func TestSubscribeAgainChangesTheLevel(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	newTask(t, e, "s", "a", 0)
	p := agentOf("kagent/x", "s1")
	first := must(e.Subscribe(ctx, p, sdd.SubscribeInput{Spec: "s"}))
	third := must(e.Subscribe(ctx, p, sdd.SubscribeInput{Spec: "s", Level: sdd.LevelDelivery}))
	if third.ID != first.ID || third.Level != sdd.LevelDelivery {
		t.Fatalf("third = %+v", third)
	}
	_, err := e.Subscribe(ctx, p, sdd.SubscribeInput{Spec: "s", Level: 4})
	wantErr(t, err, sdd.ErrInvalid)
}

func TestEndSubscriptionNeedsTheOwnerOrAnApprover(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	newTask(t, e, "s", "a", 0)
	sub := must(e.Subscribe(ctx, agentOf("kagent/x", "s1"), sdd.SubscribeInput{Spec: "s"}))
	_, err := e.EndSubscription(ctx, agentOf("kagent/y", "s9"), sub.ID)
	wantErr(t, err, sdd.ErrForbidden)
	otherApprover := approver
	otherApprover.Agent, otherApprover.Session = "kagent/y", "s9"
	_, err = e.EndSubscription(ctx, otherApprover, sub.ID)
	wantErr(t, err, sdd.ErrForbidden)
	if got := must(e.EndSubscription(ctx, approver, sub.ID)); got.State != sdd.SubEnded {
		t.Fatalf("ended = %+v", got)
	}
}
