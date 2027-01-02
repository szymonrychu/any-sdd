package engine_test

import (
	"strings"
	"testing"

	"github.com/damnedmaker/any-sdd/internal/sdd"
)

func TestNoBuildTaskStartsBeforeApproval(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	must(e.CreateSpec(ctx, writer, sdd.SpecInput{Name: "s", Title: "T"}))
	research := []string{sdd.LabelResearch}
	build := must(e.CreateTask(ctx, writer, sdd.TaskInput{Spec: "s", Title: "build"}))

	_, err := e.UpdateTask(ctx, writer, build.ID, taskStatus(sdd.TaskInProgress))
	wantErr(t, err, sdd.ErrConflict)
	if !strings.Contains(err.Error(), "spec s is draft, not approved") {
		t.Fatalf("message = %v", err)
	}
	for _, st := range []sdd.TaskStatus{sdd.TaskInProgress, sdd.TaskReview} {
		_, err = e.CreateTask(ctx, writer, sdd.TaskInput{Spec: "s", Title: "started", Status: st})
		wantErr(t, err, sdd.ErrConflict)
		_, err = e.CreateTaskTree(ctx, writer, "s", 0, []sdd.TaskNode{{Title: "ok"}, {Title: "started", Status: st}})
		wantErr(t, err, sdd.ErrConflict)
	}
	if ts := must(e.ListTasks(ctx, writer, sdd.TaskFilter{Spec: "s"})); len(ts) != 1 {
		t.Fatalf("refused creates left tasks: %+v", ts)
	}

	_, err = e.UpdateTask(ctx, writer, build.ID, sdd.TaskPatch{Labels: &research})
	wantErr(t, err, sdd.ErrConflict)
	for _, in := range []sdd.TaskInput{
		{Spec: "s", Title: "probe", Labels: research},
	} {
		moveTask(t, e, must(e.CreateTask(ctx, writer, in)).ID, sdd.TaskInProgress)
	}
	// dropping the label and starting in one call is judged without it
	probe := must(e.CreateTask(ctx, writer, sdd.TaskInput{Spec: "s", Title: "probe2", Labels: research}))
	start := sdd.TaskInProgress
	_, err = e.UpdateTask(ctx, writer, probe.ID, sdd.TaskPatch{Labels: &[]string{}, Status: &start})
	wantErr(t, err, sdd.ErrConflict)

	// once work started, the label stays: in progress, in the same call as a
	// move back, and after it
	moveTask(t, e, probe.ID, sdd.TaskInProgress)
	todo := sdd.TaskTodo
	for _, p := range []sdd.TaskPatch{{Labels: &[]string{}}, {Labels: &[]string{}, Status: &todo}} {
		_, err = e.UpdateTask(ctx, writer, probe.ID, p)
		wantErr(t, err, sdd.ErrConflict)
	}
	moveTask(t, e, probe.ID, sdd.TaskTodo)
	_, err = e.UpdateTask(ctx, writer, probe.ID, sdd.TaskPatch{Labels: &[]string{}})
	wantErr(t, err, sdd.ErrConflict)
	// a never-started task may drop it
	fresh := must(e.CreateTask(ctx, writer, sdd.TaskInput{Spec: "s", Title: "fresh", Labels: research}))
	if got := must(e.UpdateTask(ctx, writer, fresh.ID, sdd.TaskPatch{Labels: &[]string{}})); len(got.Labels) != 0 {
		t.Fatalf("labels = %v", got.Labels)
	}
}

func TestAnAutonomousAgentStartsBeforeApproval(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	auto := writer
	auto.Agent, auto.Autonomous = "team/worker", true
	unlisted := auto
	unlisted.Autonomous = false
	must(e.CreateSpec(ctx, writer, sdd.SpecInput{Name: "s", Title: "T"}))
	lock := must(e.CreateTask(ctx, writer, sdd.TaskInput{Spec: "s", Title: "lock"}))
	run := must(e.CreateTask(ctx, writer, sdd.TaskInput{Spec: "s", Title: "execute"}))

	for _, st := range []sdd.SpecStatus{sdd.SpecDraft, sdd.SpecReview} {
		if st == sdd.SpecReview {
			must(e.UpdateSpec(ctx, writer, "s", sdd.SpecPatch{Status: &st}))
		}
		for _, p := range []sdd.Principal{writer, unlisted} {
			_, err := e.UpdateTask(ctx, p, lock.ID, taskStatus(sdd.TaskInProgress))
			wantErr(t, err, sdd.ErrConflict)
		}
		started := sdd.TaskInput{Spec: "s", Title: "created " + string(st), Status: sdd.TaskInProgress}
		_, err := e.CreateTask(ctx, unlisted, started)
		wantErr(t, err, sdd.ErrConflict)
		if got := must(e.CreateTask(ctx, auto, started)); got.Status != sdd.TaskInProgress {
			t.Fatalf("%s: created = %s", st, got.Status)
		}
		for _, to := range []sdd.TaskStatus{sdd.TaskInProgress, sdd.TaskTodo} {
			if got := must(e.UpdateTask(ctx, auto, lock.ID, taskStatus(to))); got.Status != to {
				t.Fatalf("%s: lock = %s, want %s", st, got.Status, to)
			}
		}
	}
	for _, patch := range []sdd.TaskPatch{taskStatus(sdd.TaskInProgress), taskStatus(sdd.TaskReview), closeWith("commit 1a2b3c")} {
		must(e.UpdateTask(ctx, auto, run.ID, patch))
	}
}

// A new text sends an approved spec back to review; the start in the same call
// must then still move the task.
func TestAnAutonomousAgentStartsATaskItRewords(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	auto := writer
	auto.Agent, auto.Autonomous = "team/worker", true
	must(e.CreateSpec(ctx, writer, sdd.SpecInput{Name: "s", Title: "T"}))
	task := must(e.CreateTask(ctx, writer, sdd.TaskInput{Spec: "s", Title: "build"}))
	review := sdd.SpecReview
	must(e.UpdateSpec(ctx, writer, "s", sdd.SpecPatch{Status: &review}))
	must(e.Approve(ctx, approver, "s", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))

	title, start := "build more", sdd.TaskInProgress
	got := must(e.UpdateTask(ctx, auto, task.ID, sdd.TaskPatch{Title: &title, Status: &start}))
	if got.Status != start {
		t.Fatalf("status = %s", got.Status)
	}
}
