package engine_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/config"
	"github.com/szymonrychu/any-sdd/internal/engine"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// wakeEngine is an engine whose notify.wake_agent is agent.
func wakeEngine(t *testing.T, agent string) *engine.Engine {
	t.Helper()
	cfg := config.Default()
	cfg.Database = config.Database{Driver: "sqlite", URL: "file:" + filepath.Join(t.TempDir(), "sdd.db")}
	cfg.Access = config.Access{Writers: []string{"w"}, Approvers: []string{"ap"}}
	cfg.Notify.WakeAgent = agent
	e, err := engine.New(t.Context(), &cfg, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	return e
}

// draftWith creates a spec s with labels and a plan, still a draft.
func draftWith(t *testing.T, e *engine.Engine, labels ...string) {
	t.Helper()
	ctx := t.Context()
	must(e.CreateSpec(ctx, writer, sdd.SpecInput{Name: "s", Title: "T", Labels: labels}))
	must(e.AddCard(ctx, writer, "s", sdd.CardInput{Kind: sdd.DocPlan, Title: "Plan"}))
	must(e.PublishOutline(ctx, writer, "s", sdd.CardKey{Kind: sdd.DocPlan}, nil, ""))
}

func subscribers(t *testing.T, e *engine.Engine) map[string]sdd.Subscription {
	t.Helper()
	out := map[string]sdd.Subscription{}
	for _, u := range must(e.ListSubscriptions(t.Context(), approver, "s")) {
		out[u.Agent] = u
	}
	return out
}

func TestMovingToReviewSubscribesTheWakeAgent(t *testing.T) {
	for _, tc := range []struct {
		name    string
		config  string
		labels  []string
		want    string
		wantNil bool
	}{
		{"configured agent", "kagent/implementor", nil, "kagent/implementor", false},
		{"label names another", "kagent/implementor", []string{"wake:acme/builder"}, "acme/builder", false},
		{"label none", "kagent/implementor", []string{"wake:none"}, "", true},
		{"feature off", "", nil, "", true},
		{"feature off ignores the label", "", []string{"wake:acme/builder"}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := wakeEngine(t, tc.config)
			draftWith(t, e, tc.labels...)
			must(e.UpdateSpec(t.Context(), writer, "s", status(sdd.SpecReview)))
			subs := subscribers(t, e)
			if tc.wantNil {
				if len(subs) != 0 {
					t.Fatalf("subscriptions = %+v, want none", subs)
				}
				return
			}
			u, ok := subs[tc.want]
			if len(subs) != 1 || !ok || u.Origin != sdd.OriginReview || u.Level != sdd.LevelWork || u.Session != "" || u.State != sdd.SubActive {
				t.Fatalf("subscriptions = %+v, want one active review-origin level 2 sessionless %s", subs, tc.want)
			}
			if u.Cursor != lastSeq(t, e, "s") {
				t.Errorf("cursor = %d, want the spec's last event %d", u.Cursor, lastSeq(t, e, "s"))
			}
		})
	}
}

func TestAnActiveSubscriptionOfTheWakeAgentIsLeftAlone(t *testing.T) {
	e := wakeEngine(t, "kagent/implementor")
	draftWith(t, e)
	own := must(e.Subscribe(t.Context(), agentOf("kagent/implementor", "s1"), sdd.SubscribeInput{Spec: "s", Level: sdd.LevelWatch}))
	must(e.UpdateSpec(t.Context(), writer, "s", status(sdd.SpecReview)))
	if got := subscribers(t, e)["kagent/implementor"]; got.Level != sdd.LevelWatch || got.Session != "s1" || got.Origin != "" || got.Cursor != own.Cursor {
		t.Fatalf("subscription = %+v, want the agent's own untouched", got)
	}
}

func TestApproveSubscribesTheWakeAgentWhenMissing(t *testing.T) {
	e := wakeEngine(t, "kagent/implementor")
	draftWith(t, e, "wake:none")
	must(e.UpdateSpec(t.Context(), writer, "s", status(sdd.SpecReview)))
	no := []string{}
	must(e.UpdateSpec(t.Context(), writer, "s", sdd.SpecPatch{Labels: &no}))
	if len(subscribers(t, e)) != 0 {
		t.Fatal("subscribed despite wake:none")
	}
	must(e.Approve(t.Context(), approver, "s", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))
	u, ok := subscribers(t, e)["kagent/implementor"]
	if !ok || u.Origin != sdd.OriginReview {
		t.Fatalf("subscriptions = %+v", subscribers(t, e))
	}
	var approval int64
	for _, ev := range must(e.History(t.Context(), approver, sdd.HistoryFilter{Spec: "s", Limit: 1000})) {
		if ev.Kind == sdd.EvApproval {
			approval = ev.Seq
		}
	}
	if u.Cursor >= approval {
		t.Errorf("cursor %d is not before the approval event %d", u.Cursor, approval)
	}
}

func TestALabelChangedDuringReviewEndsTheOldAgentsReviewSubscription(t *testing.T) {
	for _, tc := range []struct {
		name   string
		labels []string
		want   string // the agent left active, "" for none
	}{
		{"another agent", []string{"wake:acme/builder"}, "acme/builder"},
		{"nobody", []string{"wake:none"}, ""},
		{"back to the configured agent", nil, "kagent/implementor"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := wakeEngine(t, "kagent/implementor")
			draftWith(t, e, "wake:acme/old")
			must(e.UpdateSpec(t.Context(), writer, "s", status(sdd.SpecReview)))
			own := must(e.Subscribe(t.Context(), agentOf("acme/own", "s1"), sdd.SubscribeInput{Spec: "s"}))
			labels := tc.labels
			if labels == nil {
				labels = []string{}
			}
			must(e.UpdateSpec(t.Context(), writer, "s", sdd.SpecPatch{Labels: &labels}))
			must(e.Approve(t.Context(), approver, "s", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))
			subs := subscribers(t, e)
			if subs["acme/old"].State != sdd.SubEnded {
				t.Errorf("old agent subscription = %+v, want ended", subs["acme/old"])
			}
			if subs["acme/own"].State != sdd.SubActive || subs["acme/own"].Cursor != own.Cursor {
				t.Errorf("a subscription without origin was touched: %+v", subs["acme/own"])
			}
			for agent, u := range subs {
				if agent != "acme/old" && agent != "acme/own" && (u.State == sdd.SubActive) != (agent == tc.want) {
					t.Errorf("subscription of %s = %+v, want active only for %q", agent, u, tc.want)
				}
			}
			if tc.want != "" && subs[tc.want].State != sdd.SubActive {
				t.Errorf("subscriptions = %+v, want %s active", subs, tc.want)
			}
		})
	}
}

func TestAnEndedSubscriptionWithoutOriginIsNeverRestarted(t *testing.T) {
	for _, state := range []sdd.SubState{sdd.SubEnded} {
		t.Run(string(state), func(t *testing.T) {
			e := wakeEngine(t, "kagent/implementor")
			draftWith(t, e)
			own := must(e.Subscribe(t.Context(), agentOf("kagent/implementor", "s1"), sdd.SubscribeInput{Spec: "s", Level: sdd.LevelWatch}))
			if state == sdd.SubEnded {
				must(e.EndSubscription(t.Context(), agentOf("kagent/implementor", "s1"), own.ID))
			} else if err := e.FailSubscription(t.Context(), tenantA, own.ID, "boom"); err != nil {
				t.Fatal(err)
			}
			want := subscribers(t, e)["kagent/implementor"]
			must(e.UpdateSpec(t.Context(), writer, "s", status(sdd.SpecReview)))
			must(e.Approve(t.Context(), approver, "s", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))
			if got := subscribers(t, e)["kagent/implementor"]; got != want || got.State != state {
				t.Fatalf("subscription = %+v, want it unchanged %+v", got, want)
			}
		})
	}
}

func TestACreateWithAWakeLabelThatIsNotNoneOrAnAgentIsRefused(t *testing.T) {
	e := wakeEngine(t, "kagent/implementor")
	if _, err := e.CreateSpec(t.Context(), writer, sdd.SpecInput{Name: "t", Title: "T", Labels: []string{"wake:Bad Name"}}); !errors.Is(err, sdd.ErrInvalid) {
		t.Fatalf("create err = %v, want invalid", err)
	}
}

func TestALabelsPatchWithAWakeLabelThatIsNotNoneOrAnAgentIsRefused(t *testing.T) {
	e := wakeEngine(t, "kagent/implementor")
	draftWith(t, e)
	bad := []string{"wake:Bad Name"}
	if _, err := e.UpdateSpec(t.Context(), writer, "s", sdd.SpecPatch{Labels: &bad}); !errors.Is(err, sdd.ErrInvalid) {
		t.Fatalf("update err = %v, want invalid", err)
	}
}

func TestASubscriptionEndedOnPurposeIsNotRestartedButASupersededOneIs(t *testing.T) {
	e := wakeEngine(t, "kagent/implementor")
	ctx := t.Context()
	draftWith(t, e, "wake:acme/old")
	must(e.UpdateSpec(ctx, writer, "s", status(sdd.SpecReview)))
	old := subscribers(t, e)["acme/old"]
	if old.Origin != sdd.OriginReview || old.State != sdd.SubActive {
		t.Fatalf("old = %+v", old)
	}
	// the label moves to the configured agent: old is superseded, keeping its origin
	none := []string{}
	must(e.UpdateSpec(ctx, writer, "s", sdd.SpecPatch{Labels: &none}))
	must(e.UpdateSpec(ctx, writer, "s", status(sdd.SpecDraft)))
	must(e.UpdateSpec(ctx, writer, "s", status(sdd.SpecReview)))
	if got := subscribers(t, e)["acme/old"]; got.State != sdd.SubEnded || got.Origin != sdd.OriginReview {
		t.Fatalf("superseded = %+v, want ended with origin review", got)
	}
	// the label switches back: the superseded subscription restarts
	back := []string{"wake:acme/old"}
	must(e.UpdateSpec(ctx, writer, "s", sdd.SpecPatch{Labels: &back}))
	must(e.UpdateSpec(ctx, writer, "s", status(sdd.SpecDraft)))
	must(e.UpdateSpec(ctx, writer, "s", status(sdd.SpecReview)))
	if got := subscribers(t, e)["acme/old"]; got.State != sdd.SubActive || got.Origin != sdd.OriginReview {
		t.Fatalf("after switching back = %+v, want active", got)
	}
	// a person ends it on purpose: no restart
	ended := must(e.EndSubscription(ctx, approver, old.ID))
	if ended.State != sdd.SubEnded || ended.Origin != "" {
		t.Fatalf("ended = %+v, want origin cleared", ended)
	}
	must(e.UpdateSpec(ctx, writer, "s", status(sdd.SpecDraft)))
	must(e.UpdateSpec(ctx, writer, "s", status(sdd.SpecReview)))
	must(e.Approve(ctx, approver, "s", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))
	if got := subscribers(t, e)["acme/old"]; got.State != sdd.SubEnded || got.Origin != "" {
		t.Fatalf("after an end on purpose = %+v, want it left ended", got)
	}
}

func TestAnAgentEndingItsReviewSubscriptionIsNotRestarted(t *testing.T) {
	e := wakeEngine(t, "kagent/implementor")
	ctx := t.Context()
	draftWith(t, e)
	must(e.UpdateSpec(ctx, writer, "s", status(sdd.SpecReview)))
	u := subscribers(t, e)["kagent/implementor"]
	must(e.EndSubscription(ctx, agentOf("kagent/implementor", "s1"), u.ID))
	must(e.Approve(ctx, approver, "s", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))
	if got := subscribers(t, e)["kagent/implementor"]; got.State != sdd.SubEnded {
		t.Fatalf("subscription = %+v, want it left ended", got)
	}
}

func TestAMalformedStoredWakeLabelDoesNotBlockATitleEdit(t *testing.T) {
	e := wakeEngine(t, "kagent/implementor")
	ctx := t.Context()
	draftWith(t, e)
	// a label stored before the rule existed
	if err := engine.StoreLabels(ctx, e, "s", []string{"wake:Bad Name"}); err != nil {
		t.Fatal(err)
	}
	title := "New title"
	if s, err := e.UpdateSpec(ctx, writer, "s", sdd.SpecPatch{Title: &title}); err != nil || s.Title != title {
		t.Fatalf("title edit = %+v, %v", s, err)
	}
}

func TestAFailedSubscriptionOfTheAgentRestartsAsTheWakeSubscription(t *testing.T) {
	e := wakeEngine(t, "kagent/implementor")
	draftWith(t, e)
	own := must(e.Subscribe(t.Context(), agentOf("kagent/implementor", "s1"), sdd.SubscribeInput{Spec: "s", Level: sdd.LevelWatch}))
	if err := e.FailSubscription(t.Context(), tenantA, own.ID, "boom"); err != nil {
		t.Fatal(err)
	}
	must(e.UpdateSpec(t.Context(), writer, "s", status(sdd.SpecReview)))
	got := subscribers(t, e)["kagent/implementor"]
	if got.State != sdd.SubActive || got.Origin != sdd.OriginReview || got.Level != sdd.LevelWork {
		t.Fatalf("subscription = %+v, want the active level 2 review subscription", got)
	}
}
