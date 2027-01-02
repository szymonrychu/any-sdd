package notify

import (
	"net/http"
	"strings"
	"testing"

	"github.com/damnedmaker/any-sdd/internal/sdd"
)

// same is another session of the login that subscribes alpha.
var same = agent(starter, "other")

func (h *heldRig) moveTask(id sdd.TaskID, to ...sdd.TaskStatus) {
	for _, s := range to {
		patch := sdd.TaskPatch{Status: &s}
		if s == sdd.TaskDone {
			proof := "commit 1a2b3c"
			patch.Evidence = &proof
		}
		must(h.e.UpdateTask(h.t.Context(), same, id, patch))
	}
}

func (h *heldRig) moveSpec(name string, s sdd.SpecStatus) {
	must(h.e.UpdateSpec(h.t.Context(), same, name, sdd.SpecPatch{Status: &s}))
}

// finishDep approves else and finishes its only task.
func (h *heldRig) finishDep() {
	h.toReview("else")
	must(h.e.Approve(h.t.Context(), owner, "else", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))
	h.moveTask(h.dep.ID, sdd.TaskInProgress, sdd.TaskReview, sdd.TaskDone)
}

// onlyAlpha ends the subscriptions that working on else made.
func (h *heldRig) onlyAlpha() {
	for _, u := range must(h.e.ListSubscriptions(h.t.Context(), owner, "else")) {
		must(h.e.EndSubscription(h.t.Context(), owner, u.ID))
	}
}

// freed counts the ready events a satisfied dependency recorded on alpha.
func (h *heldRig) freed() (n int) {
	for _, ev := range must(h.e.History(h.t.Context(), owner, sdd.HistoryFilter{Spec: "alpha", Limit: 1000})) {
		if ev.IsReady() && ev.Detail[sdd.DetailUnblockedBy] != "" {
			n++
		}
	}
	return n
}

func (h *heldRig) lastText() string {
	calls := h.agents.got()
	return calls[len(calls)-1].Text
}

func waitsForSpec(h *heldRig) { h.dependsOn(h.specRef("alpha"), h.specRef("else")) }

func TestAFreedSpecStartsASessionAfterItsSessionEnded(t *testing.T) {
	var edge sdd.Edge
	for _, tc := range []struct {
		name        string
		block, free func(h *heldRig)
	}{
		{"spec done", waitsForSpec, func(h *heldRig) { h.finishDep(); h.moveSpec("else", sdd.SpecDone); h.onlyAlpha() }},
		{"spec archived", waitsForSpec, func(h *heldRig) { h.moveSpec("else", sdd.SpecArchived) }},
		{"task of another spec done", waitsForTask, func(h *heldRig) { h.finishDep(); h.onlyAlpha() }},
		{"task of another spec dropped", waitsForTask, func(h *heldRig) { h.moveTask(h.dep.ID, sdd.TaskDropped) }},
		{"dependency removed",
			func(h *heldRig) { edge = h.dependsOn(h.task.Ref(), h.dep.Ref()) },
			func(h *heldRig) {
				if err := h.e.RemoveEdge(h.t.Context(), same, edge); err != nil {
					h.t.Fatal(err)
				}
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHeldRig(t, "s1", tc.block)
			h.pass() // s1 gets everything, then ends
			tc.free(h)
			h.agents.next(reply(http.StatusGone, "gone"))
			h.agents.next(reply(http.StatusAccepted, `{"session":"s2"}`))
			h.pass()
			h.pass()
			if h.paths() != "/wake /wake /start-x" || h.freed() != 1 || !strings.Contains(h.lastText(), `reason="unblocked"`) {
				t.Fatalf("paths = %s, ready events = %d", h.paths(), h.freed())
			}
		})
	}
}

func TestOnlyAFreedSpecIsTold(t *testing.T) {
	for name, block := range map[string]func(h *heldRig){
		"still blocked by a second dependency": func(h *heldRig) {
			waitsForTask(h)
			waitsForSpec(h)
			h.spec("third")
			h.dependsOn(h.specRef("alpha"), h.specRef("third"))
		},
		"already workable": func(h *heldRig) {
			waitsForTask(h)
			must(h.e.CreateTask(h.t.Context(), owner, sdd.TaskInput{Spec: "alpha", Title: "free"}))
		},
		"in review": func(h *heldRig) {
			waitsForTask(h)
			h.backToReview()
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHeldRig(t, "s1", block)
			h.moveTask(h.dep.ID, sdd.TaskDropped)
			if n := h.freed(); n != 0 {
				t.Fatalf("ready events = %d", n)
			}
		})
	}
}

func TestTheFreeingEventJoinsTheKeptChanges(t *testing.T) {
	h := newHeldRig(t, "", waitsForSpec)
	h.waits("")
	h.moveSpec("else", sdd.SpecArchived)
	h.startsOnce("/start-x")
	if text := h.lastText(); !strings.Contains(text, `kind="comment_added"`) || !strings.Contains(text, `op="ready"`) {
		t.Fatalf("text = %s", text)
	}
}

func TestRemovingASubtaskLinkTellsNothing(t *testing.T) {
	var part sdd.Edge
	h := newHeldRig(t, "s1", func(h *heldRig) {
		// the subtask waits for dep, the task only for the subtask
		sub := must(h.e.CreateTask(h.t.Context(), owner, sdd.TaskInput{Spec: "alpha", Title: "sub", PartOf: h.task.ID}))
		h.dependsOn(sub.Ref(), h.dep.Ref())
		part = sdd.Edge{From: sub.Ref(), Relation: sdd.RelPartOf, To: h.task.Ref()}
		must(h.e.Approve(h.t.Context(), owner, "alpha", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))
	})
	if err := h.e.RemoveEdge(h.t.Context(), same, part); err != nil {
		t.Fatal(err)
	}
	if n := h.freed(); n != 0 {
		t.Fatalf("ready events = %d", n)
	}
}
