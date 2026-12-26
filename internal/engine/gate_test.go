package engine_test

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/config"
	"github.com/szymonrychu/any-sdd/internal/engine"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func approveIn(t *testing.T, e *engine.Engine, p sdd.Principal, spec string) error {
	t.Helper()
	_, err := e.Approve(t.Context(), p, spec, sdd.ApprovalInput{Verdict: sdd.VerdictApprove})
	return err
}

func specStatus(t *testing.T, e *engine.Engine, spec string) sdd.SpecStatus {
	t.Helper()
	return must(e.GetSpec(t.Context(), approver, spec)).Spec.Status
}

func TestApproveIsRefusedWhileADecisionIsOpen(t *testing.T) {
	e, _ := newEngine(t)
	inReview(t, e, "s")
	d := newDecision(t, e, "s", "which store?")
	err := approveIn(t, e, approver, "s")
	wantErr(t, err, sdd.ErrConflict)
	for _, want := range []string{"1 open decision", "decision " + strconv.FormatInt(d.ID, 10), `"which store?"`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if got := specStatus(t, e, "s"); got != sdd.SpecReview {
		t.Errorf("status = %s, want review", got)
	}
	if as := must(e.ListApprovals(t.Context(), approver, "s")); len(as) != 0 {
		t.Errorf("approvals = %+v, want none", as)
	}
	must(choose(t, e, d.ID, 0))
	must(e.Approve(t.Context(), approver, "s", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))
}

func TestApproveRefusalListsEveryOpenDecisionWithLinks(t *testing.T) {
	two := []config.TenantConfig{{Name: "a", Groups: []string{"w"}}, {Name: "b", Groups: []string{"w"}}}
	for _, tc := range []struct {
		name         string
		spec, public string
		want         string
		tenants      []config.TenantConfig
	}{
		{"template", "https://sdd.example.com/p/{spec}", "", "(https://sdd.example.com/p/s#decision-1)", nil},
		{"public url", "", "https://sdd.example.com/", "(https://sdd.example.com/specs/s/approvals#decision-1)", nil},
		{"neither", "", "", `..." (/specs/s/approvals#decision-1); decision 2`, nil},
		{"public url, two tenants", "", "https://sdd.example.com/", "(https://sdd.example.com/specs/s/approvals?tenant=a#decision-1)", two},
		{"template, two tenants", "https://sdd.example.com/{tenant}/{spec}", "", "(https://sdd.example.com/a/s#decision-1)", two},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Default()
			cfg.Database = config.Database{Driver: "sqlite", URL: "file:" + filepath.Join(t.TempDir(), "sdd.db")}
			cfg.Access = config.Access{Writers: []string{"w"}, Approvers: []string{"ap"}}
			cfg.Notify.SpecURL, cfg.Server.PublicURL = tc.spec, tc.public
			cfg.Tenancy.Tenants = tc.tenants
			e, err := engine.New(t.Context(), &cfg, "")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = e.Close() })
			inReview(t, e, "s")
			newDecision(t, e, "s", strings.Repeat("x", 100))
			newDecision(t, e, "s", "second?")
			err = approveIn(t, e, approver, "s")
			wantErr(t, err, sdd.ErrConflict)
			if !strings.Contains(err.Error(), "2 open decisions") || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "decision 2 \"second?\"") {
				t.Errorf("error = %q, want it to contain %q", err, tc.want)
			}
			if tc.name == "neither" && strings.Contains(err.Error(), "http") {
				t.Errorf("error %q has an absolute link", err)
			}
		})
	}
}

func TestLockedFollowUpDoesNotBlockApproval(t *testing.T) {
	e, _ := newEngine(t)
	inReview(t, e, "s")
	root := newDecision(t, e, "s", "root?")
	must(addUnder(t, e, "s", root.ID, 2))
	must(choose(t, e, root.ID, 0))
	must(e.Approve(t.Context(), approver, "s", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))
}

func TestAgentApprovalHasTheSameGate(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	inReview(t, e, "s")
	task := must(e.CreateTask(ctx, writer, sdd.TaskInput{Spec: "s", Title: "t"}))
	agent := who(tenantA, "w", "ap")
	agent.Agent, agent.Session = "kagent/impl", "s1"
	must(e.UpdateTask(ctx, agent, task.ID, taskStatus(sdd.TaskInProgress)))
	newDecision(t, e, "s", "open?")
	wantErr(t, approveIn(t, e, agent, "s"), sdd.ErrConflict)
}

func TestRejectIsNotGated(t *testing.T) {
	e, _ := newEngine(t)
	inReview(t, e, "s")
	newDecision(t, e, "s", "open?")
	must(e.Approve(t.Context(), approver, "s", sdd.ApprovalInput{Verdict: sdd.VerdictReject}))
	if got := specStatus(t, e, "s"); got != sdd.SpecDraft {
		t.Errorf("status = %s, want draft", got)
	}
}

// readyEvents counts the ready events of spec s.
func readyEvents(t *testing.T, e *engine.Engine) int {
	t.Helper()
	n := 0
	for _, ev := range must(e.History(t.Context(), approver, sdd.HistoryFilter{Spec: "s", Limit: 1000})) {
		if ev.Kind == sdd.EvDecision && ev.Detail["op"] == "ready" {
			n++
		}
	}
	return n
}

func inProgress(t *testing.T, e *engine.Engine) {
	t.Helper()
	approved(t, e, "s")
	task := newTask(t, e, "s", "t", 0)
	moveTask(t, e, task.ID, sdd.TaskInProgress)
}

func TestReadyIsRecordedOnceWhenTheLastOpenDecisionIsAnswered(t *testing.T) {
	e, _ := newEngine(t)
	inProgress(t, e)
	a := newDecision(t, e, "s", "a?")
	b := newDecision(t, e, "s", "b?")
	must(choose(t, e, a.ID, 0))
	if n := readyEvents(t, e); n != 0 {
		t.Fatalf("ready after the first of two answers = %d", n)
	}
	must(choose(t, e, b.ID, 0))
	if n := readyEvents(t, e); n != 1 {
		t.Fatalf("ready after the last answer = %d, want 1", n)
	}
	c := newDecision(t, e, "s", "c?")
	must(e.Decide(t.Context(), writer, c.ID, sdd.DecideInput{Answer: "own"}))
	if n := readyEvents(t, e); n != 2 {
		t.Fatalf("ready after a new decision is answered = %d, want 2", n)
	}
}

func TestReadyNamesTheDecisionOnTheSpec(t *testing.T) {
	e, _ := newEngine(t)
	inProgress(t, e)
	a := newDecision(t, e, "s", "a?")
	must(choose(t, e, a.ID, 0))
	var ready []sdd.Event
	for _, ev := range must(e.History(t.Context(), approver, sdd.HistoryFilter{Spec: "s", Limit: 1000})) {
		if ev.Kind == sdd.EvDecision && ev.Detail["op"] == "ready" {
			ready = append(ready, ev)
		}
	}
	if len(ready) != 1 || ready[0].Detail["decision"] != strconv.FormatInt(a.ID, 10) || ready[0].Entity.Type != sdd.NodeSpec {
		t.Errorf("ready events = %+v, want one on the spec naming decision %d", ready, a.ID)
	}
}

func TestNoReadyOnASpecInReview(t *testing.T) {
	e, _ := newEngine(t)
	inReview(t, e, "s")
	a := newDecision(t, e, "s", "a?")
	must(choose(t, e, a.ID, 0))
	if n := readyEvents(t, e); n != 0 {
		t.Errorf("ready events = %d on a review spec", n)
	}
}

func TestWithdrawingTheLastOpenDecisionIsReady(t *testing.T) {
	e, _ := newEngine(t)
	inProgress(t, e)
	a := newDecision(t, e, "s", "a?")
	must(e.Decide(t.Context(), writer, a.ID, sdd.DecideInput{Withdraw: true}))
	if n := readyEvents(t, e); n != 1 {
		t.Errorf("ready events = %d, want 1", n)
	}
}

func TestAddingAnOpenOrUnrelatedDecisionIsNotReady(t *testing.T) {
	e, _ := newEngine(t)
	inProgress(t, e)
	a := newDecision(t, e, "s", "a?")
	must(e.AddDecision(t.Context(), writer, "s", sdd.DecisionInput{Question: "a2?", Options: []string{"a", "b"}, Recommended: -1, Chosen: -1, Replaces: a.ID}))
	if n := readyEvents(t, e); n != 0 {
		t.Errorf("ready events = %d, want 0: the replacement is still open", n)
	}
	must(e.AddDecision(t.Context(), writer, "s", sdd.DecisionInput{Question: "done?", Options: []string{"a", "b"}, Recommended: -1, Chosen: 0}))
	if n := readyEvents(t, e); n != 0 {
		t.Errorf("ready events = %d, want 0", n)
	}
}

func TestChangedAnswerIsMarkedInTheDecisionEvent(t *testing.T) {
	e, _ := newEngine(t)
	ctx := t.Context()
	inReview(t, e, "s")
	d := newDecision(t, e, "s", "q?")
	step := func(in sdd.DecideInput) map[string]string {
		must(e.Decide(ctx, writer, d.ID, in))
		evs := must(e.History(ctx, approver, sdd.HistoryFilter{Spec: "s", Limit: 1000}))
		return evs[len(evs)-1].Detail
	}
	zero, one := 0, 1
	for _, tc := range []struct {
		name     string
		in       sdd.DecideInput
		changed  string
		previous string
	}{
		{"first answer", sdd.DecideInput{Chosen: &zero}, "", ""},
		{"same pick", sdd.DecideInput{Chosen: &zero, Note: "again"}, "", ""},
		{"re-pick", sdd.DecideInput{Chosen: &one}, "true", "a"},
		{"pick to own answer", sdd.DecideInput{Answer: "mine"}, "true", "b"},
		{"same own answer", sdd.DecideInput{Answer: "mine"}, "", ""},
		{"other own answer", sdd.DecideInput{Answer: "yours"}, "true", "mine"},
		{"own answer to pick", sdd.DecideInput{Chosen: &zero}, "true", "yours"},
	} {
		got := step(tc.in)
		if got["changed"] != tc.changed || got["previous"] != tc.previous {
			t.Errorf("%s: detail = %v, want changed=%q previous=%q", tc.name, got, tc.changed, tc.previous)
		}
	}
}

func TestReplacingTheLastOpenDecisionByAnAnsweredOneIsReady(t *testing.T) {
	e, _ := newEngine(t)
	inProgress(t, e)
	a := newDecision(t, e, "s", "a?")
	must(e.AddDecision(t.Context(), writer, "s", sdd.DecisionInput{Question: "a2?", Options: []string{"a", "b"}, Recommended: -1, Chosen: 1, Replaces: a.ID}))
	if n := readyEvents(t, e); n != 1 {
		t.Errorf("ready events = %d, want 1", n)
	}
}
