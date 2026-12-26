package notify

import (
	"testing"

	"github.com/szymonrychu/any-sdd/internal/config"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func wakeAgentRig(t *testing.T) *rig {
	return newRigWith(t, func(c *config.Config) { c.Notify.WakeAgents = map[string]string{string(tenant): implementor} })
}

func TestTheSubscribedWakeAgentIsWokenOnApprovalWithTheDraftTimeAnswers(t *testing.T) {
	r := wakeAgentRig(t)
	ctx := t.Context()
	r.spec("alpha")
	d := must(r.e.AddDecision(ctx, owner, "alpha", sdd.DecisionInput{Question: "which store?", Options: []string{"sqlite", "postgres"}, Recommended: -1, Chosen: -1}))
	must(r.e.Decide(ctx, owner, d.ID, sdd.DecideInput{Answer: "use sqlite for now"}))
	r.toReview("alpha")
	r.pass()
	if got := r.wakeTexts(); len(got) != 0 {
		t.Fatalf("review woke the agent: %v", got)
	}
	must(r.e.Approve(ctx, owner, "alpha", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))
	r.pass()
	texts := r.wakeTexts()
	if len(texts) != 1 || r.agents.got()[0].Agent != implementor {
		t.Fatalf("calls = %+v, want one wake of the implementor", r.agents.got())
	}
	wantIn(t, texts[0], `reason="approved"`, "which store?", "use sqlite for now")
}

func TestReviewTimeAnswersAndRejectDoNotWakeTheWakeAgent(t *testing.T) {
	r := wakeAgentRig(t)
	ctx := t.Context()
	r.spec("alpha")
	r.toReview("alpha")
	r.answer("alpha", "an answer", owner)
	r.revise("alpha", "a changed answer", owner)
	must(r.e.AddComment(ctx, owner, "alpha", "a note"))
	must(r.e.Approve(ctx, owner, "alpha", sdd.ApprovalInput{Verdict: sdd.VerdictReject, Note: "more"}))
	r.pass()
	if got := r.wakeTexts(); len(got) != 0 {
		t.Fatalf("woken: %v", got)
	}
}
