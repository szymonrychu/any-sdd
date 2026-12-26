package notify

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/config"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

const starter = "kagent/x"

// startRig is a rig whose receiver can start a session of starter.
func startRig(t *testing.T) *rig {
	r := newRigWith(t, func(c *config.Config) {
		c.Notify.WakeAgents = map[string]string{string(tenant): starter}
		c.Notify.Start = map[string]string{starter: "start-x"}
	})
	r.n.Start = map[string]string{starter: "start-x"}
	r.n.Metrics = &Metrics{}
	return r
}

func (r *rig) paths() string {
	var out []string
	for _, c := range r.agents.got() {
		out = append(out, c.path)
	}
	return strings.Join(out, " ")
}

func TestAGoneSessionStartsOneThatTakesOverTheSubscription(t *testing.T) {
	r := startRig(t)
	r.spec("alpha")
	sub := must(r.e.Subscribe(t.Context(), agent(starter, "s1"), sdd.SubscribeInput{Spec: "alpha"}))
	for i, next := range []string{"s2", "s3"} {
		r.revise("alpha", "go", owner)
		r.agents.next(reply(http.StatusGone, "gone"))
		r.agents.next(reply(http.StatusAccepted, `{"trigger":"t","session":"`+next+`"}`))
		r.pass()
		calls := r.agents.got()
		ping, start := calls[2*i], calls[2*i+1]
		if start.IdempotencyKey != ping.IdempotencyKey || start.Text != ping.Text {
			t.Fatalf("start = %+v, ping = %+v", start, ping)
		}
		if got := r.sub(sub.ID); got.State != sdd.SubActive || got.Session != next || got.PendingFrom != 0 {
			t.Fatalf("subscription = %+v", got)
		}
	}
	if got := r.paths(); got != "/wake /start-x /wake /start-x" {
		t.Fatalf("paths = %s", got)
	}
	rec := httptest.NewRecorder()
	r.n.Metrics.ServeHTTP(rec, nil)
	if want := `any_sdd_deliveries_total{tenant="acme",spec="S-1",agent="kagent/x",kind="start"} 2`; !strings.Contains(rec.Body.String(), want) {
		t.Fatalf("metrics = %s", rec.Body.String())
	}
}

func TestAFailedStartIsRetriedWithTheSameID(t *testing.T) {
	r := startRig(t)
	r.spec("alpha")
	sub := r.subscribe("alpha", starter, sdd.LevelWork)
	r.revise("alpha", "go", owner)
	r.agents.next(reply(http.StatusNotFound, "no such hook"))
	r.pass()
	r.agents.next(reply(http.StatusAccepted, `{"session":"s2"}`))
	r.pass()
	calls := r.agents.got()
	if r.paths() != "/start-x /start-x" || calls[0].IdempotencyKey != calls[1].IdempotencyKey {
		t.Fatalf("calls = %+v", calls)
	}
	if got := r.sub(sub.ID); got.Session != "s2" || got.LastError != "" {
		t.Fatalf("subscription = %+v", got)
	}
}

func TestAStartThatNamesNoSessionIsNotRepeated(t *testing.T) {
	for _, body := range []string{`{"trigger":"t"}`, "", "accepted"} {
		t.Run(body, func(t *testing.T) { startNamingNoSession(t, body) })
	}
}

func startNamingNoSession(t *testing.T, body string) {
	r := startRig(t)
	r.spec("alpha")
	sub := r.subscribe("alpha", starter, sdd.LevelWork)
	r.revise("alpha", "go", owner)
	r.agents.next(reply(http.StatusAccepted, body))
	r.pass()
	r.revise("alpha", "again", owner)
	r.pass()
	if got := r.sub(sub.ID); r.paths() != "/start-x" || got.State != sdd.SubFailed {
		t.Fatalf("paths = %s, subscription = %+v", r.paths(), got)
	}
}

func TestApprovalStartsDespiteAnEarlierUnsubscribe(t *testing.T) {
	r := startRig(t)
	ctx := t.Context()
	r.spec("alpha")
	own := must(r.e.Subscribe(ctx, agent(starter, "s1"), sdd.SubscribeInput{Spec: "alpha"}))
	must(r.e.EndSubscription(ctx, agent(starter, "s1"), own.ID))
	r.toReview("alpha")
	must(r.e.Approve(ctx, owner, "alpha", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))
	r.agents.next(reply(http.StatusAccepted, `{"session":"s2"}`))
	r.pass()
	if got := r.sub(own.ID); r.paths() != "/start-x" || got.Session != "s2" {
		t.Fatalf("paths = %s, subscription = %+v", r.paths(), got)
	}
	wantIn(t, r.agents.got()[0].Text, `reason="approved"`, "Work the spec")
}

func TestAnAgentWithoutAStartPathStartsNothing(t *testing.T) {
	r := startRig(t)
	r.spec("alpha")
	sub := must(r.e.Subscribe(t.Context(), agent("kagent/other", "s1"), sdd.SubscribeInput{Spec: "alpha"}))
	r.revise("alpha", "go", owner)
	r.agents.next(reply(http.StatusGone, "gone"))
	r.pass()
	if got := r.sub(sub.ID); r.paths() != "/wake" || got.State != sdd.SubEnded {
		t.Fatalf("paths = %s, subscription = %+v", r.paths(), got)
	}
}

func TestAWatcherIsToldToJudgeNotToWork(t *testing.T) {
	r := startRig(t)
	r.spec("alpha")
	r.toReview("alpha")
	r.toInProgress("alpha")
	r.subscribe("alpha", "kagent/watcher", sdd.LevelWatch)
	must(r.e.AddComment(t.Context(), owner, "alpha", "a note"))
	r.pass()
	for _, c := range r.agents.got() {
		if c.Agent == "kagent/watcher" {
			wantIn(t, c.Text, "do not work the spec")
			return
		}
	}
	t.Fatalf("calls = %+v", r.agents.got())
}

func TestSubscribingWithoutASessionKeepsTheStoredOne(t *testing.T) {
	r := startRig(t)
	r.spec("alpha")
	sub := must(r.e.Subscribe(t.Context(), agent(starter, "s1"), sdd.SubscribeInput{Spec: "alpha"}))
	r.subscribe("alpha", starter, sdd.LevelWork)
	if got := r.sub(sub.ID); got.Session != "s1" {
		t.Fatalf("subscription = %+v", got)
	}
}

func TestApprovalRaisesAWatchingWakeAgentToWork(t *testing.T) {
	r := startRig(t)
	r.spec("alpha")
	sub := must(r.e.Subscribe(t.Context(), agent(starter, "s1"), sdd.SubscribeInput{Spec: "alpha", Level: sdd.LevelDelivery}))
	r.toReview("alpha")
	must(r.e.Approve(t.Context(), owner, "alpha", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))
	r.pass()
	if got := r.sub(sub.ID); got.Level != sdd.LevelWork || got.Session != "s-new" || r.paths() != "/wake" {
		t.Fatalf("paths = %s, subscription = %+v", r.paths(), got)
	}
	wantIn(t, r.agents.got()[0].Text, "Work the spec")
}

func TestApprovalOfAWakeNoneSpecStartsNothing(t *testing.T) {
	r := startRig(t)
	must(r.e.CreateSpec(t.Context(), owner, sdd.SpecInput{Name: "alpha", Title: "T", Labels: []string{"wake:none"}}))
	sub := r.subscribe("alpha", starter, sdd.LevelWork)
	r.toReview("alpha")
	must(r.e.Approve(t.Context(), owner, "alpha", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))
	r.pass()
	if got := r.sub(sub.ID); r.paths() != "" || got.State != sdd.SubActive || got.PendingFrom != 0 {
		t.Fatalf("paths = %s, subscription = %+v", r.paths(), got)
	}
}

func TestASessionSubscribedDuringAGonePingGetsTheApproval(t *testing.T) {
	r := startRig(t)
	r.spec("alpha")
	sub := must(r.e.Subscribe(t.Context(), agent(starter, "s1"), sdd.SubscribeInput{Spec: "alpha"}))
	r.toReview("alpha")
	must(r.e.Approve(t.Context(), owner, "alpha", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))
	r.agents.next(func(w http.ResponseWriter) {
		must(r.e.Subscribe(t.Context(), agent(starter, "s2"), sdd.SubscribeInput{Spec: "alpha"}))
		reply(http.StatusGone, "gone")(w)
	})
	r.pass()
	r.pass()
	calls := r.agents.got()
	if r.paths() != "/wake /wake" || calls[1].Session != "s2" || calls[1].IdempotencyKey != calls[0].IdempotencyKey {
		t.Fatalf("calls = %+v", calls)
	}
	if got := r.sub(sub.ID); got.PendingFrom != 0 {
		t.Fatalf("subscription = %+v", got)
	}
}
