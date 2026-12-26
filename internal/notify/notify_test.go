package notify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/szymonrychu/any-sdd/internal/config"
	"github.com/szymonrychu/any-sdd/internal/engine"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

const tenant = sdd.TenantID("acme")

var owner = sdd.Principal{Subject: "owner", TenantID: tenant, AllGroups: true}

func agent(name, session string) sdd.Principal {
	p := owner
	p.Subject, p.Agent, p.Session = "bot", name, session
	return p
}

type wakeCall struct {
	Tenant, Agent, Session, Group, Text string
	IdempotencyKey                      string `json:"idempotency_key"`
	auth, path                          string
}

type fakeAgents struct {
	*httptest.Server
	mu      sync.Mutex
	calls   []wakeCall
	answers []func(w http.ResponseWriter)
}

func (f *fakeAgents) next(answer func(w http.ResponseWriter)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers = append(f.answers, answer)
}

func (f *fakeAgents) got() []wakeCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]wakeCall(nil), f.calls...)
}

func reply(status int, body string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

const sent = `{"disposition":"sent","run_id":"r1","session_id":"s-new"}`

func newFakeAgents(t *testing.T) *fakeAgents {
	f := &fakeAgents{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var c wakeCall
		b, _ := io.ReadAll(r.Body)
		if json.Unmarshal(b, &c) != nil {
			http.Error(w, "bad", http.StatusNotFound)
			return
		}
		c.auth, c.path = r.Header.Get("Authorization"), r.URL.Path
		f.mu.Lock()
		f.calls = append(f.calls, c)
		answer := reply(http.StatusOK, sent)
		if len(f.answers) > 0 {
			answer, f.answers = f.answers[0], f.answers[1:]
		}
		f.mu.Unlock()
		answer(w)
	}))
	t.Cleanup(f.Close)
	return f
}

type source struct {
	*engine.Engine
	until []time.Time
}

func (s *source) PendingSpecEvents(ctx context.Context, _ sdd.TenantID, spec string, after int64, limit int) ([]sdd.Event, sdd.SpecStatus, error) {
	v, err := s.GetSpec(ctx, owner, spec)
	if err != nil {
		return nil, "", err
	}
	evs, err := s.History(ctx, owner, sdd.HistoryFilter{Spec: spec, After: after, Limit: limit})
	return evs, v.Spec.Status, err
}

func (s *source) DueSubscriptions(ctx context.Context, _ sdd.TenantID) ([]sdd.Subscription, error) {
	all, err := s.ListSubscriptions(ctx, owner, "")
	var due []sdd.Subscription
	for _, u := range all {
		if u.State == sdd.SubActive {
			due = append(due, u)
		}
	}
	return due, err
}

func (s *source) BackOff(ctx context.Context, t sdd.TenantID, id int64, msg string, until time.Time) error {
	s.until = append(s.until, until)
	return s.Engine.BackOff(ctx, t, id, msg, until)
}

type rig struct {
	t      *testing.T
	e      *engine.Engine
	src    *source
	agents *fakeAgents
	n      *Notifier
	now    time.Time
}

func newRig(t *testing.T) *rig { return newRigWith(t, nil) }

// newRigWith is newRig with the engine config adjusted by mod.
func newRigWith(t *testing.T, mod func(*config.Config)) *rig {
	t.Helper()
	cfg := config.Default()
	cfg.Database = config.Database{Driver: "sqlite", URL: "file:" + filepath.Join(t.TempDir(), "sdd.db")}
	if mod != nil {
		mod(&cfg)
	}
	e, err := engine.New(t.Context(), &cfg, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	tokenFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte("tok-1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, e: e, src: &source{Engine: e}, agents: newFakeAgents(t), now: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}
	r.n = &Notifier{Src: r.src, HTTP: http.DefaultClient, URL: r.agents.URL, TokenFile: tokenFile, Now: func() time.Time { return r.now }}
	return r
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func (r *rig) spec(name string) {
	must(r.e.CreateSpec(r.t.Context(), owner, sdd.SpecInput{Name: name, Title: "T"}))
}

func (r *rig) toReview(name string) {
	ctx := r.t.Context()
	must(r.e.AddCard(ctx, owner, name, sdd.CardInput{Kind: sdd.DocPlan, Title: "Plan"}))
	must(r.e.PublishOutline(ctx, owner, name, sdd.CardKey{Kind: sdd.DocPlan}, nil, ""))
	review := sdd.SpecReview
	must(r.e.UpdateSpec(ctx, owner, name, sdd.SpecPatch{Status: &review}))
}

func (r *rig) toInProgress(name string) {
	ctx := r.t.Context()
	must(r.e.Approve(ctx, owner, name, sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))
	task := must(r.e.CreateTask(ctx, owner, sdd.TaskInput{Spec: name, Title: "t"}))
	progress := sdd.TaskInProgress
	must(r.e.UpdateTask(ctx, owner, task.ID, sdd.TaskPatch{Status: &progress}))
}

func (r *rig) setStatus(name string, s sdd.SpecStatus) {
	must(r.e.UpdateSpec(r.t.Context(), owner, name, sdd.SpecPatch{Status: &s}))
}

func (r *rig) subscribe(spec, name string, level int) sdd.Subscription {
	return must(r.e.Subscribe(r.t.Context(), owner, sdd.SubscribeInput{Spec: spec, Agent: name, Level: level}))
}

func (r *rig) answer(spec, text string, p sdd.Principal) {
	ctx := r.t.Context()
	if p.Agent != "" {
		task := must(r.e.CreateTask(ctx, owner, sdd.TaskInput{Spec: spec, Title: "t"}))
		progress := sdd.TaskInProgress
		must(r.e.UpdateTask(ctx, p, task.ID, sdd.TaskPatch{Status: &progress}))
	}
	d := must(r.e.AddDecision(ctx, p, spec, sdd.DecisionInput{Question: "q?", Options: []string{"a", "b"}, Recommended: -1, Chosen: -1}))
	must(r.e.Decide(ctx, p, d.ID, sdd.DecideInput{Answer: text}))
}

// revise asks a decision and answers it twice, so the second answer is a
// changed one. Before it every subscription of the spec is marked as woken up
// to the first answer, so the agent had acted on it and the change wakes a
// level 2 subscription on any spec status.
func (r *rig) revise(spec, text string, p sdd.Principal) {
	ctx := r.t.Context()
	d := must(r.e.AddDecision(ctx, p, spec, sdd.DecisionInput{Question: "q?", Options: []string{"a", "b"}, Recommended: -1, Chosen: -1}))
	must(r.e.Decide(ctx, p, d.ID, sdd.DecideInput{Answer: "first"}))
	to := lastSeq(r, spec)
	for _, u := range must(r.e.ListSubscriptions(ctx, owner, spec)) {
		if ok := must(r.e.StartBatch(ctx, tenant, u.ID, u.Cursor, to)); ok {
			must(r.e.FinishBatch(ctx, tenant, u.ID, to, u.Session, u.Session, false))
		}
	}
	must(r.e.Decide(ctx, p, d.ID, sdd.DecideInput{Answer: text}))
}

func (r *rig) pass() {
	r.t.Helper()
	if err := r.n.Pass(r.t.Context(), tenant); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) sub(id int64) sdd.Subscription {
	for _, u := range must(r.e.ListSubscriptions(r.t.Context(), owner, "")) {
		if u.ID == id {
			return u
		}
	}
	r.t.Fatalf("subscription %d missing", id)
	return sdd.Subscription{}
}

func lastSeq(r *rig, spec string) int64 {
	evs := must(r.e.History(r.t.Context(), owner, sdd.HistoryFilter{Spec: spec, Limit: 1000}))
	return evs[len(evs)-1].Seq
}

func TestOnePassSendsOneBatchPerSubscription(t *testing.T) {
	r := newRig(t)
	r.spec("alpha")
	sub := r.subscribe("alpha", "kagent/x", sdd.LevelWork)
	r.revise("alpha", "three", owner)
	r.answer("alpha", "one", owner)
	r.answer("alpha", "two", owner)
	r.answer("alpha", "mine", agent("kagent/x", "s9"))
	r.pass()
	calls := r.agents.got()
	if len(calls) != 1 {
		t.Fatalf("calls = %d", len(calls))
	}
	c := calls[0]
	re := regexp.MustCompile(`^sdd:acme:` + regexp.QuoteMeta(strconv.FormatInt(sub.ID, 10)) + `:\d+-\d+$`)
	if !re.MatchString(c.IdempotencyKey) || c.Tenant != "acme" || c.Agent != "kagent/x" || c.auth != "Bearer tok-1" || !strings.HasPrefix(c.Group, "sdd:acme/") || !strings.HasSuffix(c.Group, "/kagent/x") {
		t.Fatalf("call = %+v", c)
	}
	if n := strings.Count(c.Text, "<update "); n != 3 || strings.Contains(c.Text, "chosen=mine") {
		t.Fatalf("text has %d updates: %s", n, c.Text)
	}
	got := r.sub(sub.ID)
	if got.Cursor != lastSeq(r, "alpha") || got.PendingFrom != 0 || got.Session != "s-new" || got.LastDeliveredAt == nil {
		t.Fatalf("subscription = %+v", got)
	}
	r.pass()
	if len(r.agents.got()) != 1 {
		t.Fatal("a delivered batch was sent again")
	}
}

func TestLevel1WakesOnAnyEventAboutTheSpec(t *testing.T) {
	r := newRig(t)
	r.spec("alpha")
	sub := r.subscribe("alpha", "kagent/x", sdd.LevelWatch)
	ctx := t.Context()
	must(r.e.AddCard(ctx, owner, "alpha", sdd.CardInput{Kind: sdd.DocPlan, Title: "Plan"}))
	must(r.e.PutDoc(ctx, owner, "alpha", sdd.DocInput{Kind: "notes", Body: "# n\ntext"}))
	r.pass()
	if len(r.agents.got()) != 1 {
		t.Fatalf("calls = %d", len(r.agents.got()))
	}
	a, b := must(r.e.CreateTask(ctx, owner, sdd.TaskInput{Spec: "alpha", Title: "a"})), must(r.e.CreateTask(ctx, owner, sdd.TaskInput{Spec: "alpha", Title: "b"}))
	r.pass()
	calls := len(r.agents.got())
	must(r.e.AddEdge(ctx, owner, sdd.Edge{From: a.Ref(), Relation: sdd.RelDependsOn, To: b.Ref()}))
	must(r.e.AddComment(ctx, agent("kagent/x", "s1"), "alpha", "my note"))
	r.pass()
	if len(r.agents.got()) != calls || r.sub(sub.ID).Cursor != lastSeq(r, "alpha") {
		t.Fatalf("an edge or the subscriber's own comment woke it: %d calls", len(r.agents.got()))
	}
}

func TestLevel3WakesOnlyOnDone(t *testing.T) {
	r := newRig(t)
	r.spec("alpha")
	r.toReview("alpha")
	r.subscribe("alpha", "kagent/x", sdd.LevelDelivery)
	r.answer("alpha", "ok", owner)
	r.toInProgress("alpha")
	r.pass()
	if len(r.agents.got()) != 0 {
		t.Fatalf("calls = %d", len(r.agents.got()))
	}
	r.setStatus("alpha", sdd.SpecDone)
	r.pass()
	if len(r.agents.got()) != 1 {
		t.Fatalf("calls = %d", len(r.agents.got()))
	}
	r.setStatus("alpha", sdd.SpecInProgress)
	r.setStatus("alpha", sdd.SpecDone)
	r.pass()
	if len(r.agents.got()) != 2 {
		t.Fatalf("calls = %d, want a second wake for the second done", len(r.agents.got()))
	}
}

func TestOnlyActionableWorkWakes(t *testing.T) {
	r := newRig(t)
	ctx := t.Context()
	r.spec("working")
	r.toReview("working")
	r.toInProgress("working")
	r.spec("reviewing")
	r.toReview("reviewing")
	r.spec("drafting")
	working, drafting := r.subscribe("working", "kagent/x", 0), r.subscribe("drafting", "kagent/x", 0)
	r.subscribe("reviewing", "kagent/x", 0)

	a, b := must(r.e.CreateTask(ctx, owner, sdd.TaskInput{Spec: "working", Title: "a"})), must(r.e.CreateTask(ctx, owner, sdd.TaskInput{Spec: "working", Title: "b"}))
	must(r.e.AddEdge(ctx, owner, sdd.Edge{From: a.Ref(), Relation: sdd.RelDependsOn, To: b.Ref()}))
	must(r.e.AddCard(ctx, owner, "working", sdd.CardInput{Kind: sdd.DocResearch, Topic: "t", Title: "found"}))
	must(r.e.AddComment(ctx, owner, "drafting", "a question from a person"))
	r.pass()
	if len(r.agents.got()) != 0 {
		t.Fatalf("calls = %+v", r.agents.got())
	}
	if r.sub(working.ID).Cursor != lastSeq(r, "working") || r.sub(drafting.ID).Cursor != lastSeq(r, "drafting") {
		t.Fatal("a batch that does not wake did not advance the cursor")
	}
	r.revise("reviewing", "go on", owner)
	r.pass()
	calls := r.agents.got()
	if len(calls) != 1 || !strings.Contains(calls[0].Text, "go on") {
		t.Fatalf("calls = %+v", calls)
	}
}

func TestARetryResendsTheSameBatch(t *testing.T) {
	for _, tc := range []struct {
		name   string
		answer func(http.ResponseWriter)
		state  sdd.SubState
		after  time.Duration
	}{
		{"503", reply(http.StatusServiceUnavailable, "down"), sdd.SubActive, 30 * time.Second},
		{"429", func(w http.ResponseWriter) {
			w.Header().Set("Retry-After", "7")
			reply(http.StatusTooManyRequests, "slow")(w)
		}, sdd.SubActive, 7 * time.Second},
		{"400", reply(http.StatusBadRequest, "no"), sdd.SubFailed, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t)
			r.spec("alpha")
			sub := r.subscribe("alpha", "kagent/x", sdd.LevelWork)
			r.revise("alpha", "go", owner)
			r.agents.next(tc.answer)
			r.pass()
			got := r.sub(sub.ID)
			if got.State != tc.state || got.LastError == "" || got.PendingFrom == 0 {
				t.Fatalf("subscription = %+v", got)
			}
			if tc.state == sdd.SubFailed {
				if len(r.agents.got()) != 1 {
					t.Fatalf("calls = %d", len(r.agents.got()))
				}
				return
			}
			if got.Attempts != 1 || len(r.src.until) != 1 || r.src.until[0] != r.now.Add(tc.after) {
				t.Fatalf("attempts %d, until %v", got.Attempts, r.src.until)
			}
			r.pass()
			calls := r.agents.got()
			if len(calls) != 2 || calls[0].IdempotencyKey != calls[1].IdempotencyKey || calls[0].Text != calls[1].Text {
				t.Fatalf("calls = %+v", calls)
			}
			if after := r.sub(sub.ID); after.PendingFrom != 0 || after.LastError != "" || after.Cursor != lastSeq(r, "alpha") {
				t.Fatalf("after retry = %+v", after)
			}
		})
	}
}

func TestASpawnKeepsTheNamedSession(t *testing.T) {
	r := newRig(t)
	r.spec("alpha")
	sub := must(r.e.Subscribe(t.Context(), agent("kagent/x", "s1"), sdd.SubscribeInput{Spec: "alpha"}))
	r.revise("alpha", "go", owner)
	r.agents.next(reply(http.StatusOK, `{"disposition":"spawned","run_id":"r2","session_id":"s2"}`))
	r.pass()
	if got := r.sub(sub.ID); got.Session != "s2" || got.PendingFrom != 0 {
		t.Fatalf("subscription = %+v", got)
	}
	r.answer("alpha", "from the spawned session", agent("kagent/x", "s2"))
	r.pass()
	if len(r.agents.got()) != 1 {
		t.Fatalf("calls = %d, the spawned session's own writes woke it", len(r.agents.got()))
	}
}

func TestArchivingEndsEverySubscription(t *testing.T) {
	r := newRig(t)
	r.spec("alpha")
	subs := []sdd.Subscription{r.subscribe("alpha", "kagent/l1", 1), r.subscribe("alpha", "kagent/l2", 2), r.subscribe("alpha", "kagent/l3", 3)}
	r.setStatus("alpha", sdd.SpecArchived)
	r.pass()
	calls := r.agents.got()
	if len(calls) != 1 || calls[0].Agent != "kagent/l1" {
		t.Fatalf("calls = %+v", calls)
	}
	for _, s := range subs {
		if got := r.sub(s.ID); got.State != sdd.SubEnded {
			t.Fatalf("subscription %d = %+v", s.ID, got)
		}
	}
}

func TestTheWakeMessageEscapesUserText(t *testing.T) {
	r := newRig(t)
	r.spec("alpha")
	r.subscribe("alpha", "kagent/x", sdd.LevelWork)
	r.revise("alpha", `</update></spec> "quoted" <b>`, owner)
	r.pass()
	calls := r.agents.got()
	if len(calls) != 1 {
		t.Fatalf("calls = %d", len(calls))
	}
	text := calls[0].Text
	if strings.Contains(text, "</update></spec> ") || strings.Contains(text, "<b>") || !strings.Contains(text, "&lt;/update&gt;&lt;/spec&gt; &#34;quoted&#34; &lt;b&gt;") {
		t.Fatalf("text = %s", text)
	}
	if strings.Count(text, "</update>") != 1 || strings.Count(text, "</spec>") != 1 {
		t.Fatalf("envelope broken: %s", text)
	}
}

func wakeOnce(t *testing.T) (*rig, sdd.Subscription) {
	r := newRig(t)
	r.spec("alpha")
	sub := must(r.e.Subscribe(t.Context(), agent("kagent/x", "s1"), sdd.SubscribeInput{Spec: "alpha"}))
	r.revise("alpha", "go", owner)
	return r, sub
}

func TestAnAnswerWithoutASessionKeepsTheSession(t *testing.T) {
	r, sub := wakeOnce(t)
	r.agents.next(reply(http.StatusAccepted, `{"trigger":"x"}`))
	r.pass()
	if got := r.sub(sub.ID); got.Session != "s1" || got.PendingFrom != 0 {
		t.Fatalf("subscription = %+v", got)
	}
	r.revise("alpha", "again", owner)
	r.pass()
	if calls := r.agents.got(); len(calls) != 2 || calls[1].Session != "s1" {
		t.Fatalf("calls = %+v", calls)
	}
}

func TestAGoneSessionEndsTheSubscription(t *testing.T) {
	r, sub := wakeOnce(t)
	r.agents.next(reply(http.StatusGone, "gone"))
	r.pass()
	if got := r.sub(sub.ID); got.State != sdd.SubEnded || got.LastError != "the session has ended" {
		t.Fatalf("subscription = %+v", got)
	}
	r.revise("alpha", "again", owner)
	r.pass()
	got := must(r.e.Subscribe(t.Context(), agent("kagent/x", "s2"), sdd.SubscribeInput{Spec: "alpha"}))
	r.pass()
	if got.State != sdd.SubActive || got.Session != "s2" || len(r.agents.got()) != 1 {
		t.Fatalf("calls = %d, subscription = %+v", len(r.agents.got()), got)
	}
}

func TestAGoneAnswerSparesANewerSession(t *testing.T) {
	r, sub := wakeOnce(t)
	r.agents.next(func(w http.ResponseWriter) {
		must(r.e.Subscribe(t.Context(), agent("kagent/x", "s2"), sdd.SubscribeInput{Spec: "alpha"}))
		reply(http.StatusGone, "gone")(w)
	})
	r.pass()
	if got := r.sub(sub.ID); got.State != sdd.SubActive || got.Session != "s2" {
		t.Fatalf("subscription = %+v", got)
	}
	r.pass()
	calls := r.agents.got()
	if len(calls) != 2 || calls[1].Session != "s2" || calls[1].IdempotencyKey != calls[0].IdempotencyKey {
		t.Fatalf("calls = %+v", calls)
	}
}
