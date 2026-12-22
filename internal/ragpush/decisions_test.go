package ragpush_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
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
	files := ragpush.Render(ragpush.Input{View: v, Docs: docs, Graph: sdd.Graph{Spec: "beta"}, Decisions: decisions})
	checkGolden(t, "decisions_", files)
}

func checkGolden(t *testing.T, prefix string, files []ragpush.File) {
	t.Helper()
	for _, f := range files {
		name := filepath.Join("testdata", prefix+strings.ReplaceAll(f.Path, "/", "_"))
		var meta []string
		for _, k := range slices.Sorted(maps.Keys(f.Meta)) {
			meta = append(meta, k+"="+f.Meta[k])
		}
		got := f.Body + "\n--- meta: " + strings.Join(meta, " ") + "\n"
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

func TestRenderRetiredDecisionsGolden(t *testing.T) {
	spec := sdd.Spec{ID: 2, Name: "gamma", Title: "Gamma", Status: sdd.SpecDraft}
	decisions := []sdd.Decision{
		{ID: 11, Spec: "gamma", Question: "Which image (first try)?", Options: []string{"own", "existing"}, Recommended: 0, Chosen: -1, ReplacedBy: 15},
		{ID: 12, Spec: "gamma", Question: "Which image (second try)?", Options: []string{"own", "existing"}, Recommended: 0, Chosen: -1, ReplacedBy: 15},
		{ID: 15, Spec: "gamma", Question: "Which image?", Options: []string{"own", "existing"}, Recommended: 0, Chosen: -1},
		{ID: 16, Spec: "gamma", Question: "Needed at all?", Options: []string{"yes", "no"}, Recommended: -1, Chosen: -1, Withdrawn: true, Note: "not needed"},
	}
	docs := []sdd.Document{{DocMeta: sdd.DocMeta{Spec: "gamma", Kind: sdd.DocPlan, Version: 1},
		Body: "[[decision:11]]\n\n[[decision:16]]\n"}}
	v := sdd.SpecView{Spec: spec, Docs: []sdd.DocMeta{docs[0].DocMeta}}
	checkGolden(t, "retired_", ragpush.Render(ragpush.Input{View: v, Docs: docs, Graph: sdd.Graph{Spec: "gamma"}, Decisions: decisions}))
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
	cardDoc := fmt.Sprintf("specs/alpha/plan/card-%d.md", root.ID)
	if !strings.Contains(first[cardDoc], "Which road?") || strings.Contains(first[cardDoc], "[[decision:") {
		t.Errorf("%s = %q, want the open decision, no marker", cardDoc, first[cardDoc])
	}
	if !strings.Contains(first["specs/alpha/index.md"], "Which road?") {
		t.Errorf("index.md lacks the decision: %q", first["specs/alpha/index.md"])
	}
	south := 1
	if _, err := f.svc.Decide(ctx, f.p, d.ID, sdd.DecideInput{Chosen: &south, Note: "south it is"}); err != nil {
		t.Fatal(err)
	}
	if rep, err := f.pushOnce(); err != nil || rep.Specs != 1 {
		t.Fatalf("pass after the answer: %+v %v", rep, err)
	}
	ups := f.rag.uploads()
	if got := ups[len(ups)-1].files[cardDoc]; !strings.Contains(got, "south it is") || !strings.Contains(got, "south (chosen)") {
		t.Errorf("%s after the answer = %q", cardDoc, got)
	}
}

func TestRenderShowsTheOwnAnswer(t *testing.T) {
	at := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	spec := sdd.Spec{ID: 3, Name: "delta", Title: "Delta", Status: sdd.SpecDraft}
	decisions := []sdd.Decision{{ID: 1, Spec: "delta", Question: "Which?", Options: []string{"a", "b"}, Recommended: 0, Chosen: -1,
		Answer: "something else", DecidedBy: "owner", DecidedAt: &at}}
	docs := []sdd.Document{{DocMeta: sdd.DocMeta{Spec: "delta", Kind: sdd.DocPlan, Version: 1}, Body: "[[decision:1]]\n"}}
	v := sdd.SpecView{Spec: spec, Docs: []sdd.DocMeta{docs[0].DocMeta}}
	var all strings.Builder
	for _, f := range ragpush.Render(ragpush.Input{View: v, Docs: docs, Graph: sdd.Graph{Spec: "delta"}, Decisions: decisions}) {
		all.WriteString(f.Body)
	}
	for _, want := range []string{"Own answer: something else", "Answer: something else."} {
		if !strings.Contains(all.String(), want) {
			t.Errorf("render lacks %q:\n%s", want, all.String())
		}
	}
}

func TestDecisionIndexShowsALockedDecisionAsLocked(t *testing.T) {
	spec := sdd.Spec{ID: 3, Name: "delta", Title: "Delta", Status: sdd.SpecDraft}
	ds := []sdd.Decision{{ID: 3, Spec: "delta", Question: "Follow-up?", Options: []string{"a", "b"}, Chosen: -1, Parent: 1, ParentOption: 2, Locked: true}}
	var index string
	for _, f := range ragpush.Render(ragpush.Input{View: sdd.SpecView{Spec: spec}, Graph: sdd.Graph{Spec: "delta"}, Decisions: ds}) {
		index += f.Body
	}
	if !strings.Contains(index, "Decision 3 (locked): Follow-up?") {
		t.Errorf("index = %q", index)
	}
}

func TestRenderFollowUpNamesItsParentOptionAndState(t *testing.T) {
	decisions := []sdd.Decision{
		{ID: 1, Spec: "eps", Question: "Which image?", Options: []string{"own", "existing"}, OptionIDs: []int{1, 2}, Recommended: -1, Chosen: -1},
		{ID: 2, Spec: "eps", Question: "Which base?", Options: []string{"alpine", "debian"}, OptionIDs: []int{1, 2}, Recommended: -1, Chosen: -1, Parent: 1, ParentOption: 2, Locked: true},
	}
	docs := []sdd.Document{{DocMeta: sdd.DocMeta{Spec: "eps", Kind: sdd.DocPlan, Version: 1}, Body: "[[decision:2]]\n"}}
	v := sdd.SpecView{Spec: sdd.Spec{ID: 3, Name: "eps", Title: "Eps", Status: sdd.SpecDraft}, Docs: []sdd.DocMeta{docs[0].DocMeta}}
	for _, f := range ragpush.Render(ragpush.Input{View: v, Docs: docs, Graph: sdd.Graph{Spec: "eps"}, Decisions: decisions}) {
		switch f.Path {
		case "specs/eps/plan.md":
			if !strings.Contains(f.Body, "**Decision 2 (locked):** Which base?\n\nFollow-up of decision 1 (existing).") {
				t.Errorf("plan.md lacks the follow-up line:\n%s", f.Body)
			}
		case "specs/eps/index.md":
			if !strings.Contains(f.Body, "- Decision 2 (locked): Which base? (Follow-up of decision 1 (existing))") || strings.Contains(f.Body, "Decision 1 (open): Which image? (Follow") {
				t.Errorf("index.md follow-up lines wrong:\n%s", f.Body)
			}
		}
	}
}
