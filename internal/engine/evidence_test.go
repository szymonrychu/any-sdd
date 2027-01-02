package engine_test

import (
	"strings"
	"testing"

	"github.com/damnedmaker/any-sdd/internal/sdd"
)

func closeWith(evidence string) sdd.TaskPatch {
	st := sdd.TaskDone
	return sdd.TaskPatch{Status: &st, Evidence: &evidence}
}

func TestCriticalAgentNeedsEvidenceToCloseATask(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	agent := agentOf("kagent/x", "s1")
	id := newTask(t, e, "s", "t", 0).ID
	moveTask(t, e, id, sdd.TaskInProgress, sdd.TaskReview)

	for _, patch := range []sdd.TaskPatch{taskStatus(sdd.TaskDone), closeWith(" \n ")} {
		_, err := e.UpdateTask(ctx, agent, id, patch)
		wantErr(t, err, sdd.ErrInvalid)
		for _, want := range []string{"evidence", "test run, commit or log line"} {
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("error %q does not say %q", err, want)
			}
		}
	}
	if got := must(e.GetTask(ctx, agent, id)); got.Status != sdd.TaskReview {
		t.Fatalf("refused close left the task %s", got.Status)
	}

	got := must(e.UpdateTask(ctx, agent, id, closeWith("  go test ./... ok\n")))
	if got.Status != sdd.TaskDone || got.Evidence != "go test ./... ok" {
		t.Fatalf("closed task = %+v", got)
	}
	if list := must(e.ListTasks(ctx, agent, sdd.TaskFilter{Spec: "s"})); list[0].Evidence != got.Evidence {
		t.Fatalf("listed task = %+v", list[0])
	}
	for _, ev := range must(e.History(ctx, writer, sdd.HistoryFilter{Task: id, Limit: 100})) {
		for _, v := range ev.Detail {
			if strings.Contains(v, "go test") {
				t.Fatalf("event %s carries the evidence", ev.Kind)
			}
		}
	}
}

func TestStoredEvidenceClosesATaskUntilWorkGoesBack(t *testing.T) {
	stored := "commit 1a2b3c"
	for _, tc := range []struct {
		name string
		path []sdd.TaskStatus // after the evidence was stored on a task in review
		keep bool
	}{
		{"given with an earlier update", nil, true},
		{"rework", []sdd.TaskStatus{sdd.TaskInProgress, sdd.TaskReview}, false},
		{"reopened", []sdd.TaskStatus{sdd.TaskDone, sdd.TaskTodo, sdd.TaskInProgress, sdd.TaskReview}, false},
		{"dropped and restored", []sdd.TaskStatus{sdd.TaskInProgress, sdd.TaskDropped, sdd.TaskTodo, sdd.TaskInProgress, sdd.TaskReview}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _ := newEngine(t)
			ctx := t.Context()
			agent := agentOf("kagent/x", "s1")
			id := newTask(t, e, "s", "t", 0).ID
			moveTask(t, e, id, sdd.TaskInProgress, sdd.TaskReview)
			must(e.UpdateTask(ctx, agent, id, sdd.TaskPatch{Evidence: &stored}))
			moveTask(t, e, id, tc.path...) // a person, who needs no evidence
			got, err := e.UpdateTask(ctx, agent, id, taskStatus(sdd.TaskDone))
			if !tc.keep {
				wantErr(t, err, sdd.ErrInvalid)
				return
			}
			if err != nil || got.Evidence != stored {
				t.Fatalf("close = %+v, %v", got, err)
			}
		})
	}
}

func TestEvidenceIsLimitedAndNotEchoed(t *testing.T) {
	e, _ := newEngine(t)
	id := newTask(t, e, "s", "t", 0).ID
	long := strings.Repeat("x", 1001)
	_, err := e.UpdateTask(t.Context(), writer, id, sdd.TaskPatch{Evidence: &long})
	wantErr(t, err, sdd.ErrInvalid)
	if strings.Contains(err.Error(), "xx") {
		t.Fatalf("error echoes the value: %q", err)
	}
	fits := " " + long[1:] + " "
	must(e.UpdateTask(t.Context(), writer, id, sdd.TaskPatch{Evidence: &fits}))
}

func TestAgentCannotBlankTheEvidenceOfADoneTask(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	agent := agentOf("kagent/x", "s1")
	id := newTask(t, e, "s", "t", 0).ID
	moveTask(t, e, id, sdd.TaskInProgress, sdd.TaskReview)
	must(e.UpdateTask(ctx, agent, id, closeWith("commit 1a2b3c")))
	blank := " "
	_, err := e.UpdateTask(ctx, agent, id, sdd.TaskPatch{Evidence: &blank})
	wantErr(t, err, sdd.ErrInvalid)
	assignee := "bob" // another edit of a done task is not refused, nor is other evidence
	other := "commit 4d5e6f"
	got := must(e.UpdateTask(ctx, agent, id, sdd.TaskPatch{Assignee: &assignee, Evidence: &other}))
	if got.Evidence != other {
		t.Fatalf("task = %+v", got)
	}
	must(e.UpdateTask(ctx, writer, id, sdd.TaskPatch{Evidence: &blank})) // a person may
	// where nothing is stored, an empty evidence removes nothing
	must(e.UpdateTask(ctx, agent, id, sdd.TaskPatch{Evidence: &blank}))
}
