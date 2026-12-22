package engine_test

import (
	"slices"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/engine"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// seqOf returns the seq of the decision event with op for decision id, or of
// the first event of kind when id is 0.
func seqOf(t *testing.T, e *engine.Engine, kind sdd.EventKind, op string) int64 {
	t.Helper()
	var seq int64
	for _, ev := range must(e.History(t.Context(), approver, sdd.HistoryFilter{Spec: "s", Limit: 1000})) {
		if ev.Kind == kind && (op == "" || ev.Detail["op"] == op) {
			seq = ev.Seq
		}
	}
	if seq == 0 {
		t.Fatalf("no %s %s event", kind, op)
	}
	return seq
}

func answeredIDs(t *testing.T, e *engine.Engine, wokeTo, to int64) []int64 {
	t.Helper()
	wc := must(e.WakeContext(t.Context(), tenantA, "s", wokeTo, to))
	var ids []int64
	for _, d := range wc.Answered {
		ids = append(ids, d.ID)
	}
	return ids
}

func TestWakeContextListsAnswersGivenSinceTheLastWake(t *testing.T) {
	e, _ := newEngine(t)
	inReview(t, e, "s")
	draft := newDecision(t, e, "s", "drafted?")
	must(choose(t, e, draft.ID, 0))
	must(e.Approve(t.Context(), approver, "s", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))
	approval := seqOf(t, e, sdd.EvApproval, "")
	b := newDecision(t, e, "s", "b?")
	c := newDecision(t, e, "s", "c?")
	must(choose(t, e, b.ID, 1))
	afterB := lastSeq(t, e, "s")
	must(choose(t, e, c.ID, 0))
	ready := seqOf(t, e, sdd.EvDecision, "ready")
	late := newDecision(t, e, "s", "late?")
	must(choose(t, e, late.ID, 0))
	last := lastSeq(t, e, "s")

	for _, tc := range []struct {
		name       string
		wokeTo, to int64
		want       []int64
	}{
		{"the first wake lists every answer", 0, approval, []int64{draft.ID}},
		{"a wake lists the answers of earlier batches that did not wake", approval, ready, []int64{b.ID, c.ID}},
		{"a wake after one that delivered b lists only c", afterB, ready, []int64{c.ID}},
		{"the next wake lists only what came after the last one", ready, last, []int64{late.ID}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := answeredIDs(t, e, tc.wokeTo, tc.to); !slices.Equal(got, tc.want) {
				t.Fatalf("answered = %v, want %v", got, tc.want)
			}
		})
	}
	if wc := must(e.WakeContext(t.Context(), tenantA, "s", approval, ready)); wc.Answered[0].Answer == "" {
		t.Errorf("answer is empty: %+v", wc.Answered)
	}
}

func TestWakeContextOrdersAnswersByTheirLatestAnswer(t *testing.T) {
	e, _ := newEngine(t)
	inReview(t, e, "s")
	a := newDecision(t, e, "s", "a?")
	b := newDecision(t, e, "s", "b?")
	c := newDecision(t, e, "s", "c?")
	must(choose(t, e, c.ID, 0))
	must(choose(t, e, a.ID, 0))
	must(choose(t, e, b.ID, 0))
	must(choose(t, e, c.ID, 1)) // a changed answer counts as the newest
	if got, want := answeredIDs(t, e, 0, lastSeq(t, e, "s")), []int64{a.ID, b.ID, c.ID}; !slices.Equal(got, want) {
		t.Fatalf("answered = %v, want %v", got, want)
	}
}
