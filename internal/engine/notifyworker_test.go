package engine_test

import (
	"testing"
	"time"

	"github.com/szymonrychu/any-sdd/internal/engine"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func settled(e *engine.Engine) {
	engine.SetNow(e, func() time.Time { return time.Now().Add(time.Hour) })
}

func TestAQuietSubscriptionAdvancesToTheScannedSeq(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	newTask(t, e, "quiet", "q", 0)
	newTask(t, e, "busy", "b", 0)
	quiet := must(e.Subscribe(ctx, agentOf("kagent/x", "s1"), sdd.SubscribeInput{Spec: "quiet"}))
	busy := must(e.Subscribe(ctx, agentOf("kagent/x", "s1"), sdd.SubscribeInput{Spec: "busy"}))
	for i := range 30 {
		newTask(t, e, "busy", string(rune('a'+i)), 0)
	}
	newTask(t, e, "quiet", "q2", 0)
	settled(e)

	events, status := must2(e.PendingSpecEvents(ctx, tenantA, "quiet", quiet.Cursor, 5))
	if len(events) != 1 || events[0].Spec != "quiet" || status != sdd.SpecDraft {
		t.Fatalf("events = %+v, status %s", events, status)
	}
	last := events[len(events)-1].Seq
	if !must(e.AdvanceCursor(ctx, tenantA, quiet.ID, quiet.Cursor, last)) {
		t.Fatal("advance refused")
	}
	if must(e.AdvanceCursor(ctx, tenantA, quiet.ID, quiet.Cursor, last)) {
		t.Fatal("a stale advance passed")
	}
	subs := must(e.ListSubscriptions(ctx, writer, ""))
	for _, u := range subs {
		if u.ID == quiet.ID && u.Cursor != last || u.ID == busy.ID && u.Cursor != busy.Cursor {
			t.Fatalf("subscriptions = %+v", subs)
		}
	}
}

func TestStartBatchIsCompareAndSet(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	newTask(t, e, "s", "a", 0)
	sub := must(e.Subscribe(ctx, agentOf("kagent/x", "s1"), sdd.SubscribeInput{Spec: "s"}))
	to := sub.Cursor + 5
	first, second := must(e.StartBatch(ctx, tenantA, sub.ID, sub.Cursor, to)), must(e.StartBatch(ctx, tenantA, sub.ID, sub.Cursor, to+1))
	if !first || second {
		t.Fatalf("first %v, second %v", first, second)
	}
	got := must(e.ListSubscriptions(ctx, writer, "s"))[0]
	if got.PendingFrom != sub.Cursor+1 || got.PendingTo != to {
		t.Fatalf("pending = %d-%d", got.PendingFrom, got.PendingTo)
	}
}

func TestFinishBatchKeepsANewerSession(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	newTask(t, e, "s", "a", 0)
	sub := must(e.Subscribe(ctx, agentOf("kagent/x", "s1"), sdd.SubscribeInput{Spec: "s"}))
	to := sub.Cursor + 3
	must(e.StartBatch(ctx, tenantA, sub.ID, sub.Cursor, to))
	must(e.Subscribe(ctx, agentOf("kagent/x", "s2"), sdd.SubscribeInput{Spec: "s"}))
	if !must(e.FinishBatch(ctx, tenantA, sub.ID, to, "s1", "s3", false)) {
		t.Fatal("finish refused")
	}
	got := must(e.ListSubscriptions(ctx, writer, "s"))[0]
	if got.Cursor != to || got.Session != "s2" || got.PendingFrom != 0 || got.LastDeliveredAt == nil {
		t.Fatalf("subscription = %+v", got)
	}
}

func must2[A, B any](a A, b B, err error) (A, B) {
	if err != nil {
		panic(err)
	}
	return a, b
}
