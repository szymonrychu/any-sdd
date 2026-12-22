package notify

import (
	"strings"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/config"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

const implementor = "kagent/implementor"

func wakeRig(t *testing.T) *rig {
	return newRigWith(t, func(c *config.Config) {
		c.Notify.SpecURL = "https://sdd.example.com/p/{spec}"
	})
}

func (r *rig) wakeTexts() []string {
	var out []string
	for _, c := range r.agents.got() {
		out = append(out, c.Text)
	}
	return out
}

func wantIn(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(text, p) {
			t.Errorf("text lacks %q:\n%s", p, text)
		}
	}
}

func TestAnAgentIsWokenOnApprovalAndOncePerReadyState(t *testing.T) {
	r := wakeRig(t)
	ctx := t.Context()
	r.spec("alpha")
	r.toReview("alpha")
	d := must(r.e.AddDecision(ctx, owner, "alpha", sdd.DecisionInput{Question: "which store?", Options: []string{"sqlite", "postgres"}, Recommended: -1, Chosen: -1}))
	must(r.e.Decide(ctx, owner, d.ID, sdd.DecideInput{Answer: "use sqlite for now"}))
	r.subscribe("alpha", implementor, sdd.LevelWork) // after the answer: the first wake still lists it
	r.pass()
	if got := r.wakeTexts(); len(got) != 0 {
		t.Fatalf("an answer in review woke the agent: %v", got)
	}

	must(r.e.Approve(ctx, owner, "alpha", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))
	r.pass()
	r.pass()
	texts := r.wakeTexts()
	if len(texts) != 1 || r.agents.got()[0].Agent != implementor {
		t.Fatalf("calls = %+v, want one wake of the implementor", r.agents.got())
	}
	wantIn(t, texts[0], `name="S-1"`, `reason="approved"`, "https://sdd.example.com/p/alpha", "which store?", "use sqlite for now", "<answered>")

	// the agent starts a task, asks a task-scoped question; the owner answers it
	task := must(r.e.CreateTask(ctx, owner, sdd.TaskInput{Spec: "alpha", Title: "build it"}))
	progress := sdd.TaskInProgress
	me := agent(implementor, "s1")
	must(r.e.UpdateTask(ctx, me, task.ID, sdd.TaskPatch{Status: &progress}))
	q := must(r.e.AddDecision(ctx, me, task.Ref().String(), sdd.DecisionInput{Question: "which index?", Options: []string{"a", "b"}, Recommended: -1, Chosen: -1}))
	r.pass()
	if len(r.wakeTexts()) != 1 {
		t.Fatalf("the agent's own writes woke it: %v", r.wakeTexts())
	}
	must(r.e.Decide(ctx, owner, q.ID, sdd.DecideInput{Answer: "the b-tree"}))
	r.pass()
	r.pass()
	texts = r.wakeTexts()
	if len(texts) != 2 {
		t.Fatalf("wakes = %d, want 2", len(texts))
	}
	wantIn(t, texts[1], `reason="follow-ups answered"`, "which index?", "the b-tree", `task="`+task.Ref().String()+`"`, "build it", `status="in_progress"`)
	if strings.Contains(texts[1], "use sqlite for now") {
		t.Errorf("the second wake repeats an answer of the first:\n%s", texts[1])
	}

	r.pass()
	if len(r.wakeTexts()) != 2 {
		t.Fatal("a wake without a new ready state")
	}
}

func TestTheWakeContextIsEscapedAndCapped(t *testing.T) {
	r := wakeRig(t)
	ctx := t.Context()
	r.spec("alpha")
	r.toReview("alpha")
	d := must(r.e.AddDecision(ctx, owner, "alpha", sdd.DecisionInput{Question: `<q> "x"`, Options: []string{"a", "b"}, Recommended: -1, Chosen: -1}))
	must(r.e.Decide(ctx, owner, d.ID, sdd.DecideInput{Answer: `</answered></spec> <b>`}))
	r.subscribe("alpha", implementor, sdd.LevelWork)
	for i := range 150 {
		must(r.e.CreateTask(ctx, owner, sdd.TaskInput{Spec: "alpha", Title: strings.Repeat("t", 150) + string(rune('a'+i%26))}))
	}
	must(r.e.Approve(ctx, owner, "alpha", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))
	r.pass()
	texts := r.wakeTexts()
	if len(texts) != 1 {
		t.Fatalf("wakes = %d", len(texts))
	}
	text := texts[0]
	if len(text) > maxText {
		t.Errorf("text is %d bytes, over %d", len(text), maxText)
	}
	wantIn(t, text, "&lt;/answered&gt;&lt;/spec&gt; &lt;b&gt;", "&lt;q&gt; &#34;x&#34;", "open tasks are not shown")
	if strings.Count(text, "</spec>") != 1 || strings.Count(text, "</answered>") != 1 || strings.Count(text, "</open-tasks>") != 1 {
		t.Errorf("envelope broken:\n%s", text)
	}
}

func TestAWakeListsTheAnswersSinceTheLastWakeNotOnlyTheRound(t *testing.T) {
	r := wakeRig(t)
	ctx := t.Context()
	r.spec("alpha")
	r.toReview("alpha")
	must(r.e.Approve(ctx, owner, "alpha", sdd.ApprovalInput{Verdict: sdd.VerdictApprove}))
	r.subscribe("alpha", implementor, sdd.LevelWork)
	r.pass()
	ask := func(q string) sdd.Decision {
		return must(r.e.AddDecision(ctx, owner, "alpha", sdd.DecisionInput{Question: q, Options: []string{"a", "b"}, Recommended: -1, Chosen: -1}))
	}
	d1, d2 := ask("first one?"), ask("second one?")
	must(r.e.Decide(ctx, owner, d1.ID, sdd.DecideInput{Answer: "answer one"}))
	must(r.e.AddComment(ctx, owner, "alpha", "a note"))
	r.pass()
	texts := r.wakeTexts()
	if len(texts) != 1 {
		t.Fatalf("wakes = %d, want the comment wake", len(texts))
	}
	wantIn(t, texts[0], "first one?", "answer one")

	must(r.e.Decide(ctx, owner, d2.ID, sdd.DecideInput{Answer: "answer two"}))
	r.pass()
	texts = r.wakeTexts()
	if len(texts) != 2 {
		t.Fatalf("wakes = %d, want the ready wake", len(texts))
	}
	wantIn(t, texts[1], `reason="follow-ups answered"`, "second one?", "answer two")
	if strings.Contains(texts[1], "answer one") {
		t.Errorf("the ready wake repeats the answer the comment wake delivered:\n%s", texts[1])
	}
}

func TestAChangedAnswerWakesOnlyWhenTheAgentActedOnTheEarlierOne(t *testing.T) {
	r := wakeRig(t)
	ctx := t.Context()
	r.spec("alpha")
	r.toReview("alpha")
	r.subscribe("alpha", implementor, sdd.LevelWork)
	r.pass()
	base := len(r.wakeTexts())
	ask := func(q string) sdd.Decision {
		return must(r.e.AddDecision(ctx, owner, "alpha", sdd.DecisionInput{Question: q, Options: []string{"a", "b"}, Recommended: -1, Chosen: -1}))
	}
	a, b := ask("a?"), ask("b?")
	must(r.e.Decide(ctx, owner, a.ID, sdd.DecideInput{Answer: "one"}))
	must(r.e.Decide(ctx, owner, a.ID, sdd.DecideInput{Answer: "two"})) // B is still open
	r.pass()
	if n := len(r.wakeTexts()) - base; n != 0 {
		t.Fatalf("a change of an answer the agent never saw woke it: %d wakes", n)
	}
	must(r.e.Decide(ctx, owner, b.ID, sdd.DecideInput{Ask: "which one?"})) // wakes and delivers A
	r.pass()
	if n := len(r.wakeTexts()) - base; n != 1 {
		t.Fatalf("wakes = %d, want the information request", n)
	}
	must(r.e.Decide(ctx, owner, a.ID, sdd.DecideInput{Answer: "three"}))
	r.pass()
	texts := r.wakeTexts()
	if len(texts) != base+2 || !strings.Contains(texts[base+1], "answer changed") {
		t.Fatalf("a change of an answer the agent acted on did not wake: %v", texts)
	}
}

func TestAChangeOfTheAgentsOwnAnswerWakesIt(t *testing.T) {
	r := wakeRig(t)
	ctx := t.Context()
	r.spec("alpha")
	r.toReview("alpha")
	task := must(r.e.CreateTask(ctx, owner, sdd.TaskInput{Spec: "alpha", Title: "build it"}))
	progress := sdd.TaskInProgress
	me := agent(implementor, "s1")
	must(r.e.UpdateTask(ctx, me, task.ID, sdd.TaskPatch{Status: &progress}))
	r.pass()
	base := len(r.wakeTexts())
	ask := func(q string) sdd.Decision {
		return must(r.e.AddDecision(ctx, owner, "alpha", sdd.DecisionInput{Question: q, Options: []string{"a", "b"}, Recommended: -1, Chosen: -1}))
	}
	a := ask("a?")
	ask("b?")
	must(r.e.Decide(ctx, me, a.ID, sdd.DecideInput{Answer: "mine"}))
	must(r.e.Decide(ctx, owner, a.ID, sdd.DecideInput{Answer: "the owner's"})) // B is still open
	r.pass()
	texts := r.wakeTexts()
	if len(texts) != base+1 || !strings.Contains(texts[base], "answer changed") {
		t.Fatalf("a change of the agent's own answer did not wake it once: %v", texts[base:])
	}
}
