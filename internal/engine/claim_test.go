package engine_test

import (
	"testing"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func TestAgentClaimBound(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	inReview(t, e, "s")
	task := must(e.CreateTask(ctx, writer, sdd.TaskInput{Spec: "s", Title: "t"}))
	agent := who(tenantA, "w", "ap")
	agent.Agent, agent.Session = "kagent/impl", "s1"

	_, err := e.Approve(ctx, agent, "s", sdd.ApprovalInput{Verdict: sdd.VerdictApprove})
	wantErr(t, err, sdd.ErrForbidden)
	must(e.Subscribe(ctx, agent, sdd.SubscribeInput{Spec: "s"}))
	_, err = e.Approve(ctx, agent, "s", sdd.ApprovalInput{Verdict: sdd.VerdictApprove})
	wantErr(t, err, sdd.ErrForbidden)

	open := must(e.AddDecision(ctx, writer, "s", sdd.DecisionInput{Question: "q", Options: []string{"a", "b"}, Recommended: 0, Chosen: -1}))
	taken := must(e.AddDecision(ctx, writer, "s", sdd.DecisionInput{Question: "q2", Options: []string{"a", "b"}, Recommended: 0, Chosen: 0}))
	one := 1
	_, err = e.Decide(ctx, agent, open.ID, sdd.DecideInput{Chosen: &one})
	wantErr(t, err, sdd.ErrForbidden)
	_, err = e.Decide(ctx, agent, open.ID, sdd.DecideInput{Answer: "own"})
	wantErr(t, err, sdd.ErrForbidden)

	must(e.UpdateTask(ctx, agent, task.ID, taskStatus(sdd.TaskInProgress)))

	if d := must(e.Decide(ctx, agent, open.ID, sdd.DecideInput{Chosen: &one, Note: "why"})); d.Chosen != 1 {
		t.Fatalf("decision = %+v", d)
	}
	_, err = e.Decide(ctx, agent, taken.ID, sdd.DecideInput{Chosen: &one})
	wantErr(t, err, sdd.ErrConflict)
	_, err = e.Decide(ctx, agent, taken.ID, sdd.DecideInput{Answer: "own"})
	wantErr(t, err, sdd.ErrConflict)
	must(e.Approve(ctx, agent, "s", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))

	inReview(t, e, "p")
	must(e.Approve(ctx, approver, "p", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))
}
