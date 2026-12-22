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
	changed = decision("answered", "changed", "true")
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
	}{
		{"plain answer on in_progress is listed, does not wake", "", sdd.SpecInProgress, []sdd.Event{plain}, 1, false},
		{"plain answer on approved does not wake", "", sdd.SpecApproved, []sdd.Event{plain}, 1, false},
		{"ready wakes", "", sdd.SpecInProgress, []sdd.Event{plain, ready}, 2, true},
		{"changed answer wakes", "", sdd.SpecInProgress, []sdd.Event{changed}, 1, true},
		{"a comment still wakes on in_progress", "", sdd.SpecInProgress, []sdd.Event{plain, comment}, 2, true},
		{"task status wakes on approved", "", sdd.SpecApproved, []sdd.Event{status}, 1, true},
		{"review-origin in review: approve wakes", sdd.OriginReview, sdd.SpecReview, []sdd.Event{plain, approval("approve")}, 2, true},
		{"review-origin approved by the batch wakes once approved", sdd.OriginReview, sdd.SpecApproved, []sdd.Event{plain, approval("approve")}, 2, true},
		{"review-origin in review: reject does not wake", sdd.OriginReview, sdd.SpecDraft, []sdd.Event{approval("reject")}, 1, false},
		{"review-origin in review: plain answer does not wake", sdd.OriginReview, sdd.SpecReview, []sdd.Event{plain}, 1, false},
		{"review-origin in review: changed answer does not wake", sdd.OriginReview, sdd.SpecReview, []sdd.Event{changed}, 1, false},
		{"review-origin in review: comment does not wake", sdd.OriginReview, sdd.SpecReview, []sdd.Event{comment}, 1, false},
		{"review-origin in review: info requested does not wake", sdd.OriginReview, sdd.SpecReview, []sdd.Event{info}, 1, false},
		{"review-origin once approved behaves as a normal subscription", sdd.OriginReview, sdd.SpecApproved, []sdd.Event{comment}, 1, true},
		{"normal level 2 in review: plain answer does not wake", "", sdd.SpecReview, []sdd.Event{plain}, 1, false},
		{"normal level 2 in review: changed answer wakes", "", sdd.SpecReview, []sdd.Event{changed}, 1, true},
		{"normal level 2 in review: info requested wakes", "", sdd.SpecReview, []sdd.Event{info}, 1, true},
		{"normal level 2 in review: approval wakes", "", sdd.SpecReview, []sdd.Event{approval("reject")}, 1, true},
		{"normal level 2 in review: comment does not wake", "", sdd.SpecReview, []sdd.Event{comment}, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			listed, wake := wakes(sdd.LevelWork, "kagent/x", tc.origin, tc.status, tc.batch)
			if len(listed) != tc.listed || wake != tc.wake {
				t.Fatalf("listed %d wake %v, want %d %v", len(listed), wake, tc.listed, tc.wake)
			}
		})
	}
}

func TestWakesIgnoreTheAgentsOwnWrites(t *testing.T) {
	own := decision("ready", "agent", "kagent/x")
	if listed, wake := wakes(sdd.LevelWork, "kagent/x", "", sdd.SpecInProgress, []sdd.Event{own}); len(listed) != 0 || wake {
		t.Fatalf("listed %d wake %v", len(listed), wake)
	}
}

func TestLevelOneStillWakesOnAnAnswer(t *testing.T) {
	if _, wake := wakes(sdd.LevelWatch, "kagent/x", "", sdd.SpecDraft, []sdd.Event{plain}); !wake {
		t.Fatal("level 1 did not wake")
	}
}
