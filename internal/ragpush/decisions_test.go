package ragpush_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/szymonrychu/any-sdd/internal/ragpush"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func TestRenderDecisionsGolden(t *testing.T) {
	at := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	spec := sdd.Spec{ID: 1, Name: "beta", Title: "Beta", Status: sdd.SpecDraft}
	task := sdd.Ref{Type: sdd.NodeTask, ID: 5}
	decisions := []sdd.Decision{
		{ID: 1, Spec: "beta", Question: "Which image?", Options: []string{"own image", "existing image"}, Recommended: 0, Chosen: -1, Note: "context for the owner"},
		{ID: 2, Spec: "beta", Question: "Who answers?", Options: []string{"writers", "approvers"}, Recommended: 0, Chosen: 1,
			Note: "approvers only", DecidedBy: "owner", DecidedAt: &at},
		{ID: 3, Spec: "beta", Task: &task, Question: "Not placed anywhere?", Options: []string{"yes", "no"}, Recommended: -1, Chosen: -1},
	}
	docs := []sdd.Document{{DocMeta: sdd.DocMeta{Spec: "beta", Kind: sdd.DocPlan, Version: 1},
		Body: "Intro.\n\n[[decision:1]]\n\nMiddle.\n\n[[decision:2]]\n\n[[decision:99]]\n\n```\n[[decision:3]]\n```\n"}}
	v := sdd.SpecView{Spec: spec, Docs: []sdd.DocMeta{docs[0].DocMeta}}
	files := ragpush.Render(v, docs, nil, sdd.Graph{Spec: "beta"}, decisions)
	for _, f := range files {
		name := filepath.Join("testdata", "decisions_"+strings.ReplaceAll(f.Path, "/", "_"))
		got := f.Body + "\n--- meta: " + f.Meta["sdd_spec"] + " " + f.Meta["sdd_kind"] + " " + f.Meta["sdd_status"] + "\n"
		if *update {
			if err := os.WriteFile(name, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(name)
		if err != nil || string(want) != got {
			t.Errorf("%s differs from %s (run with -update to rewrite)\ngot:\n%s", f.Path, name, got)
		}
	}
}

func TestAnsweringADecisionPushesItsNewText(t *testing.T) {
	f := newFixture(t)
	f.spec("alpha")
	ctx := t.Context()
	root, err := f.svc.AddCard(ctx, f.p, "alpha", sdd.CardInput{Kind: sdd.DocPlan, Title: "Plan", Body: "Intro."})
	if err != nil {
		t.Fatal(err)
	}
	d, err := f.svc.AddDecision(ctx, f.p, "alpha", sdd.DecisionInput{Question: "Which road?", Options: []string{"north", "south"}, Recommended: 0, Chosen: -1, Card: root.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.PublishOutline(ctx, f.p, "alpha", sdd.CardKey{Kind: sdd.DocPlan}, nil, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pushOnce(); err != nil {
		t.Fatal(err)
	}
	first := f.rag.uploads()[0].files
	if !strings.Contains(first["specs/alpha/plan.md"], "Which road?") || strings.Contains(first["specs/alpha/plan.md"], "[[decision:") {
		t.Errorf("plan.md = %q, want the open decision, no marker", first["specs/alpha/plan.md"])
	}
	if !strings.Contains(first["specs/alpha/index.md"], "Which road?") {
		t.Errorf("index.md lacks the decision: %q", first["specs/alpha/index.md"])
	}
	if _, err := f.svc.Decide(ctx, f.p, d.ID, 1, "south it is"); err != nil {
		t.Fatal(err)
	}
	if rep, err := f.pushOnce(); err != nil || rep.Specs != 1 {
		t.Fatalf("pass after the answer: %+v %v", rep, err)
	}
	ups := f.rag.uploads()
	if got := ups[len(ups)-1].files["specs/alpha/plan.md"]; !strings.Contains(got, "south it is") || !strings.Contains(got, "south (chosen)") {
		t.Errorf("plan.md after the answer = %q", got)
	}
}
