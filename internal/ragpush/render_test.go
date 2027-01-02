package ragpush_test

import (
	"flag"
	"strings"
	"testing"
	"time"

	"github.com/damnedmaker/any-sdd/internal/ragpush"
	"github.com/damnedmaker/any-sdd/internal/sdd"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func TestRenderFileSet(t *testing.T) {
	at := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	spec := sdd.Spec{ID: 1, Name: "alpha", Title: "Alpha", Status: sdd.SpecInProgress, Labels: []string{"core", "go"}}
	t1 := sdd.Task{ID: 1, Spec: "alpha", Title: "Build it", Body: "Do the thing.", Kind: sdd.KindTask, Status: sdd.TaskInProgress, Assignee: "ann"}
	t2 := sdd.Task{ID: 2, Spec: "alpha", Title: "Sub step", Kind: sdd.KindTask, Status: sdd.TaskTodo, Blocked: true}
	t3 := sdd.Task{ID: 3, Spec: "alpha", Title: "Need a decision", Kind: sdd.KindTask, Status: sdd.TaskTodo}
	t4 := sdd.Task{ID: 4, Spec: "alpha", Title: "Done before", Kind: sdd.KindTask, Status: sdd.TaskDone, Evidence: "commit 1a2b3c"}
	edges := []sdd.Edge{
		{From: t2.Ref(), Relation: sdd.RelPartOf, To: t1.Ref()},
		{From: t2.Ref(), Relation: sdd.RelDependsOn, To: t3.Ref()},
		{From: t2.Ref(), Relation: sdd.RelDependsOn, To: t4.Ref()},
		{From: t1.Ref(), Relation: sdd.RelPartOf, To: spec.Ref()},
	}
	g := sdd.Graph{Spec: "alpha", Edges: edges, Nodes: []sdd.Node{
		{Ref: spec.Ref(), Title: "Alpha", Status: "in_progress"},
		{Ref: t1.Ref(), Title: t1.Title, Status: "in_progress"},
		{Ref: t2.Ref(), Title: t2.Title, Status: "todo"},
		{Ref: t3.Ref(), Title: t3.Title, Status: "todo"},
		{Ref: t4.Ref(), Title: t4.Title, Status: "done"},
	}}
	meta := func(k sdd.DocKind, v int) sdd.DocMeta { return sdd.DocMeta{Spec: "alpha", Kind: k, Version: v} }
	docs := []sdd.Document{
		{DocMeta: meta(sdd.DocPlan, 2), Body: "Plan body.\n"},
		{DocMeta: sdd.DocMeta{Spec: "alpha", Kind: sdd.DocResearch, Version: 1, Topic: "storage"}, Body: "Research body.\n"},
		{DocMeta: meta(sdd.DocImplPlan, 1), Body: "Impl body.\n", ImplPlan: &sdd.ImplPlan{
			Goal: "Ship it", Architecture: "One binary", TechStack: "Go", Constraints: []string{"no cgo"}, ReviewFocus: []string{"access"}}},
		{DocMeta: meta(sdd.DocRetro, 1), Body: "Retro body.\n"},
		{DocMeta: meta("adr", 3), Body: "ADR body.\n"},
	}
	v := sdd.SpecView{Spec: spec, Progress: sdd.Progress{Done: 1, Total: 3, Percent: 33},
		Approval: &sdd.Approval{Verdict: sdd.VerdictApprove, ByName: "bob", At: at, Note: "good"}}
	for _, d := range docs {
		v.Docs = append(v.Docs, d.DocMeta)
	}
	g.Mermaid = sdd.Mermaid(g)
	card := func(id int, title, body string, children ...sdd.OutlineNode) sdd.OutlineNode {
		return sdd.OutlineNode{Card: sdd.Card{ID: id, Title: title, Body: body}, Children: children}
	}
	caching := sdd.CardKey{Kind: sdd.DocResearch, Topic: "Caching"}
	trees := map[sdd.CardKey][]sdd.OutlineNode{
		{Kind: sdd.DocPlan}:     {card(10, "Plan root", "Root body.\n", card(11, "Choice", "Before.\n\n[[decision:7]]\n"))},
		{Kind: sdd.DocImplPlan}: {card(30, "Steps", "Step one.\n")},
		caching:                 {card(20, "Cache notes", "Unpublished notes.\n")},
	}
	v.Trees = []sdd.CardKey{{Kind: sdd.DocPlan}, {Kind: sdd.DocImplPlan}, caching}
	decisions := []sdd.Decision{{ID: 7, Spec: "alpha", Question: "Which cache?", Options: []string{"lru", "none"}, Recommended: 0, Chosen: -1}}

	t1ref := t1.Ref()
	comments := []sdd.Comment{
		{ID: 5, Spec: "alpha", Body: "Spec remark.", CreatedBy: "ann", CreatedAt: at},
		{ID: 6, Spec: "alpha", Task: &t1ref, Body: "Task remark.", CreatedBy: "bob", CreatedAt: at},
	}
	in := ragpush.Input{View: v, Docs: docs, Trees: trees, Tasks: []sdd.Task{t1, t2, t3, t4}, Graph: g, Decisions: decisions, Comments: comments,
		Links: ragpush.Links{Base: "https://sdd.example.com", Tenant: "t1"}}
	files := ragpush.Render(in)
	checkGolden(t, "", files)
	var paths []string
	for _, f := range files {
		paths = append(paths, f.Path)
	}
	wantPaths := "specs/alpha/index.md specs/alpha/plan.md specs/alpha/plan/card-10.md specs/alpha/plan/card-11.md " +
		"specs/alpha/research-storage.md specs/alpha/impl-plan.md specs/alpha/impl-plan/card-30.md specs/alpha/retro.md specs/alpha/adr.md " +
		"specs/alpha/research-caching.md specs/alpha/research-caching/card-20.md specs/alpha/tasks.md " +
		"specs/alpha/tasks/T-1.md specs/alpha/tasks/T-2.md specs/alpha/tasks/T-3.md specs/alpha/tasks/T-4.md"
	if strings.Join(paths, " ") != wantPaths {
		t.Errorf("paths %v", paths)
	}
	in.Links.Base = ""
	if idx := ragpush.Render(in)[0].Body; !strings.Contains(idx, "- Link: /specs/S-1\n") || !strings.Contains(idx, "plan version 2: /specs/S-1/outline/plan/doc?version=2\n") {
		t.Errorf("index without a base has no site paths:\n%s", idx)
	}
}

func TestIndexNamesTheWaitingNote(t *testing.T) {
	spec := sdd.Spec{ID: 1, Name: "alpha", Title: "Alpha", Waiting: "live check", WaitingDate: "2027-01-04"}
	idx := ragpush.Render(ragpush.Input{View: sdd.SpecView{Spec: spec}})[0].Body
	if !strings.Contains(idx, "- Waiting: live check (2027-01-04)\n") {
		t.Errorf("index:\n%s", idx)
	}
}

func TestLinksNameTheTenant(t *testing.T) {
	spec := sdd.Spec{ID: 1, Name: "alpha", Title: "Alpha"}
	key := sdd.CardKey{Kind: sdd.DocPlan}
	files := ragpush.Render(ragpush.Input{
		View:  sdd.SpecView{Spec: spec, Trees: []sdd.CardKey{key}},
		Trees: map[sdd.CardKey][]sdd.OutlineNode{key: {{Card: sdd.Card{ID: 10, Title: "Root"}}}},
		Tasks: []sdd.Task{{ID: 1, Spec: "alpha", Title: "Build it"}},
		Links: ragpush.Links{Tenant: "t1", Query: "t1"},
	})
	want := map[string]string{
		"specs/alpha/plan/card-10.md": "- Link: /specs/S-1/outline/plan?card=10&tenant=t1\n",
		"specs/alpha/tasks/T-1.md":    "- Link: /tasks/T-1?tenant=t1\n",
	}
	for _, f := range files {
		if w, ok := want[f.Path]; ok {
			if !strings.Contains(f.Body, w) {
				t.Errorf("%s lacks %q:\n%s", f.Path, w, f.Body)
			}
			delete(want, f.Path)
		}
	}
	if len(want) != 0 {
		t.Errorf("files missing: %v", want)
	}
}
