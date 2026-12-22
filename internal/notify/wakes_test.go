package notify

import (
	"testing"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func decision(op string, kv ...string) sdd.Event {
	d := map[string]string{"op": op}
	for i := 0; i+1 < len(kv); i += 2 {
		d[kv[i]] = kv[i+1]
	}
	return sdd.Event{Kind: sdd.EvDecision, Detail: d}
}

func approval(verdict string) sdd.Event {
	return sdd.Event{Kind: sdd.EvApproval, Detail: map[string]string{"verdict": verdict}}
}

var (
	plain   = decision("answered")
	changed = withSeq(decision("answered", "changed", "true", "decision", "7"), 10)
	actedOn = map[int64]int64{7: 5}
	ready   = decision("ready")
	info    = decision("info_requested")
	comment = sdd.Event{Kind: sdd.EvComment}
	status  = sdd.Event{Kind: sdd.EvSpecStatus, Detail: map[string]string{"to": "in_progress"}}
)

func TestWakes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		origin string
		status sdd.SpecStatus
		batch  []sdd.Event
		listed int
		wake   bool
		acted  map[int64]int64
	}{
		{"plain answer on in_progress is listed, does not wake", "", sdd.SpecInProgress, []sdd.Event{plain}, 1, false, nil},
		{"plain answer on approved does not wake", "", sdd.SpecApproved, []sdd.Event{plain}, 1, false, nil},
		{"ready wakes", "", sdd.SpecInProgress, []sdd.Event{plain, ready}, 2, true, nil},
		{"changed answer wakes", "", sdd.SpecInProgress, []sdd.Event{changed}, 1, true, actedOn},
		{"changed answer of a decision the agent did not act on is only listed", "", sdd.SpecInProgress, []sdd.Event{changed}, 1, false, nil},
		{"changed answer of another decision is only listed", "", sdd.SpecInProgress, []sdd.Event{changed}, 1, false, map[int64]int64{8: 5}},
		{"changed answer the agent answered after the change is only listed", "", sdd.SpecInProgress, []sdd.Event{changed}, 1, false, map[int64]int64{7: 11}},
		{"a comment still wakes on in_progress", "", sdd.SpecInProgress, []sdd.Event{plain, comment}, 2, true, nil},
		{"task status wakes on approved", "", sdd.SpecApproved, []sdd.Event{status}, 1, true, nil},
		{"review-origin in review: approve wakes", sdd.OriginReview, sdd.SpecReview, []sdd.Event{plain, approval("approve")}, 2, true, nil},
		{"review-origin approved by the batch wakes once approved", sdd.OriginReview, sdd.SpecApproved, []sdd.Event{plain, approval("approve")}, 2, true, nil},
		{"review-origin in review: reject does not wake", sdd.OriginReview, sdd.SpecDraft, []sdd.Event{approval("reject")}, 1, false, nil},
		{"review-origin in review: plain answer does not wake", sdd.OriginReview, sdd.SpecReview, []sdd.Event{plain}, 1, false, nil},
		{"review-origin in review: changed answer does not wake", sdd.OriginReview, sdd.SpecReview, []sdd.Event{changed}, 1, false, nil},
		{"review-origin in review: comment does not wake", sdd.OriginReview, sdd.SpecReview, []sdd.Event{comment}, 1, false, nil},
		{"review-origin in review: info requested does not wake", sdd.OriginReview, sdd.SpecReview, []sdd.Event{info}, 1, false, nil},
		{"review-origin once approved behaves as a normal subscription", sdd.OriginReview, sdd.SpecApproved, []sdd.Event{comment}, 1, true, nil},
		{"normal level 2 in review: plain answer does not wake", "", sdd.SpecReview, []sdd.Event{plain}, 1, false, nil},
		{"normal level 2 in review: changed answer wakes", "", sdd.SpecReview, []sdd.Event{changed}, 1, true, actedOn},
		{"normal level 2 in review: info requested wakes", "", sdd.SpecReview, []sdd.Event{info}, 1, true, nil},
		{"normal level 2 in review: approval wakes", "", sdd.SpecReview, []sdd.Event{approval("reject")}, 1, true, nil},
		{"normal level 2 in review: comment does not wake", "", sdd.SpecReview, []sdd.Event{comment}, 1, false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			listed, wake := wakes(sdd.LevelWork, "kagent/x", tc.origin, tc.status, tc.batch, tc.acted)
			if len(listed) != tc.listed || wake != tc.wake {
				t.Fatalf("listed %d wake %v, want %d %v", len(listed), wake, tc.listed, tc.wake)
			}
		})
	}
}

func TestWakesIgnoreTheAgentsOwnWrites(t *testing.T) {
	own := decision("ready", "agent", "kagent/x")
	if listed, wake := wakes(sdd.LevelWork, "kagent/x", "", sdd.SpecInProgress, []sdd.Event{own}, nil); len(listed) != 0 || wake {
		t.Fatalf("listed %d wake %v", len(listed), wake)
	}
}

func TestLevelOneStillWakesOnAnAnswer(t *testing.T) {
	if _, wake := wakes(sdd.LevelWatch, "kagent/x", "", sdd.SpecDraft, []sdd.Event{plain}, nil); !wake {
		t.Fatal("level 1 did not wake")
	}
}

func TestReasonCountsOnlyTriggeringEvents(t *testing.T) {
	batch := []sdd.Event{changed, info}
	if got := reason(sdd.LevelWork, batch, nil); got != "information requested" {
		t.Fatalf("reason with a changed answer not acted on = %q", got)
	}
	if got := reason(sdd.LevelWork, batch, actedOn); got != "answer changed" {
		t.Fatalf("reason with a changed answer acted on = %q", got)
	}
}

func withSeq(ev sdd.Event, seq int64) sdd.Event {
	ev.Seq = seq
	return ev
}

func TestReasonOfALevelOneWakeNamesAChangedAnswer(t *testing.T) {
	if got := reason(sdd.LevelWatch, []sdd.Event{changed}, nil); got != "answer changed" {
		t.Fatalf("reason = %q", got)
	}
}

func TestAnAgentAnswerAfterTheChangeDoesNotMakeTheChangeTrigger(t *testing.T) {
	if ownerTrigger(changed, map[int64]int64{7: 11}) {
		t.Fatal("an answer of the agent after the changed answer made it wake")
	}
	if !ownerTrigger(changed, map[int64]int64{7: 9}) {
		t.Fatal("an answer of the agent before the changed answer did not make it wake")
	}
}
