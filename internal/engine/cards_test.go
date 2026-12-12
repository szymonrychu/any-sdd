package engine_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/engine"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

var planKey = sdd.CardKey{Kind: sdd.DocPlan}

// cardTree creates spec s with the plan tree root(a(a1), b, c) and returns
// the card ids by title.
func cardTree(t *testing.T, e *engine.Engine) map[string]int {
	t.Helper()
	must(e.CreateSpec(t.Context(), writer, sdd.SpecInput{Name: "s", Title: "T"}))
	ids := map[string]int{}
	for _, c := range []struct{ title, parent string }{{"root", ""}, {"a", "root"}, {"b", "root"}, {"c", "root"}, {"a1", "a"}} {
		in := sdd.CardInput{Kind: sdd.DocPlan, Parent: ids[c.parent], Position: 99, Title: c.title}
		ids[c.title] = must(e.AddCard(t.Context(), writer, "s", in)).ID
	}
	return ids
}

// shape renders the outline as title(children...) and fails on positions
// that are not 0..n-1 within each sibling list.
func shape(t *testing.T, e *engine.Engine, key sdd.CardKey) string {
	t.Helper()
	var walk func([]sdd.OutlineNode) string
	walk = func(ns []sdd.OutlineNode) string {
		var parts []string
		for i, n := range ns {
			if n.Position != i {
				t.Errorf("%s at position %d, want %d", n.Title, n.Position, i)
			}
			s := n.Title
			if len(n.Children) > 0 {
				s += "(" + walk(n.Children) + ")"
			}
			parts = append(parts, s)
		}
		return strings.Join(parts, " ")
	}
	return walk(must(e.Outline(t.Context(), writer, "s", key)))
}

func TestCardTreeHasOneRoot(t *testing.T) {
	e, _ := newEngine(t)
	ids := cardTree(t, e)
	ctx := t.Context()
	_, err := e.AddCard(ctx, writer, "s", sdd.CardInput{Kind: sdd.DocPlan, Title: "second root"})
	wantErr(t, err, sdd.ErrInvalid)
	_, err = e.MoveCard(ctx, writer, "s", ids["root"], ids["b"], 0)
	wantErr(t, err, sdd.ErrInvalid)
	_, err = e.MoveCard(ctx, writer, "s", ids["b"], 0, 0)
	wantErr(t, err, sdd.ErrInvalid)
	must(e.AddCard(ctx, writer, "s", sdd.CardInput{Kind: sdd.DocResearch, Topic: "x", Title: "other tree root"}))
	if got := shape(t, e, planKey); got != "root(a(a1) b c)" {
		t.Fatalf("outline = %s", got)
	}
}

func TestAddCardInsertsAtPosition(t *testing.T) {
	e, _ := newEngine(t)
	ids := cardTree(t, e)
	must(e.AddCard(t.Context(), writer, "s", sdd.CardInput{Kind: sdd.DocPlan, Parent: ids["root"], Position: 1, Title: "new"}))
	if got := shape(t, e, planKey); got != "root(a(a1) new b c)" {
		t.Fatalf("outline = %s", got)
	}
}

func TestMoveCardTakesBranchAndRenumbers(t *testing.T) {
	cases := []struct {
		name, card, parent string
		position           int
		want               string
	}{
		{"under a later sibling, past the end", "a", "c", 9, "root(b c(a(a1)))"},
		{"down among siblings", "a", "root", 2, "root(b c a(a1))"},
		{"up among siblings", "c", "root", 0, "root(c a(a1) b)"},
		{"out of a branch", "a1", "root", 1, "root(a a1 b c)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, _ := newEngine(t)
			ids := cardTree(t, e)
			must(e.MoveCard(t.Context(), writer, "s", ids[c.card], ids[c.parent], c.position))
			if got := shape(t, e, planKey); got != c.want {
				t.Fatalf("outline = %s, want %s", got, c.want)
			}
		})
	}
}

func TestMoveCardRefusals(t *testing.T) {
	e, _ := newEngine(t)
	ids := cardTree(t, e)
	ctx := t.Context()
	other := must(e.AddCard(ctx, writer, "s", sdd.CardInput{Kind: sdd.DocRetro, Title: "retro root"}))
	must(e.CreateSpec(ctx, writer, sdd.SpecInput{Name: "s2", Title: "T"}))
	foreign := must(e.AddCard(ctx, writer, "s2", sdd.CardInput{Kind: sdd.DocPlan, Title: "s2 root"}))
	cases := []struct {
		name         string
		card, parent int
		want         error
	}{
		{"under itself", ids["a"], ids["a"], sdd.ErrConflict},
		{"under its own child", ids["a"], ids["a1"], sdd.ErrConflict},
		{"into another kind's tree", ids["b"], other.ID, sdd.ErrInvalid},
		{"into another spec's tree", ids["b"], foreign.ID, sdd.ErrInvalid},
		{"a card of another spec", foreign.ID, ids["b"], sdd.ErrNotFound},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := e.MoveCard(ctx, writer, "s", c.card, c.parent, 0)
			wantErr(t, err, c.want)
		})
	}
	if got := shape(t, e, planKey); got != "root(a(a1) b c)" {
		t.Fatalf("outline = %s", got)
	}
}

func TestDeleteCardRemovesBranch(t *testing.T) {
	e, _ := newEngine(t)
	ids := cardTree(t, e)
	if err := e.DeleteCard(t.Context(), writer, "s", ids["a"]); err != nil {
		t.Fatal(err)
	}
	if got := shape(t, e, planKey); got != "root(b c)" {
		t.Fatalf("outline = %s", got)
	}
	title := "x"
	_, err := e.UpdateCard(t.Context(), writer, "s", ids["a1"], sdd.CardPatch{Title: &title})
	wantErr(t, err, sdd.ErrNotFound)
}

func TestCardWritesOnArchivedSpecConflict(t *testing.T) {
	e, _ := newEngine(t)
	ids := cardTree(t, e)
	ctx := t.Context()
	must(e.UpdateSpec(ctx, writer, "s", status(sdd.SpecArchived)))
	title := "x"
	_, addErr := e.AddCard(ctx, writer, "s", sdd.CardInput{Kind: sdd.DocPlan, Parent: ids["root"], Title: "x"})
	_, updErr := e.UpdateCard(ctx, writer, "s", ids["a"], sdd.CardPatch{Title: &title})
	_, movErr := e.MoveCard(ctx, writer, "s", ids["a"], ids["b"], 0)
	for _, err := range []error{addErr, updErr, movErr, e.DeleteCard(ctx, writer, "s", ids["a"])} {
		wantErr(t, err, sdd.ErrConflict)
	}
}

func TestCardWritesRecordEvents(t *testing.T) {
	e, _ := newEngine(t)
	ids := cardTree(t, e)
	ctx := t.Context()
	body := "b"
	must(e.UpdateCard(ctx, writer, "s", ids["b"], sdd.CardPatch{Body: &body}))
	must(e.MoveCard(ctx, writer, "s", ids["b"], ids["a"], 0))
	if err := e.DeleteCard(ctx, writer, "s", ids["c"]); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, ev := range must(e.History(ctx, writer, sdd.HistoryFilter{Spec: "s"})) {
		if ev.Kind == sdd.EvCardChanged {
			got = append(got, ev.Detail["op"]+" "+ev.Detail["card"]+" "+ev.Detail["kind"])
		}
	}
	want := []string{"add 1 plan", "add 2 plan", "add 3 plan", "add 4 plan", "add 5 plan", "update 3 plan", "move 3 plan", "delete 4 plan"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("events = %q, want %q", got, want)
	}
}

func TestCompile(t *testing.T) {
	node := func(title, body string, children ...sdd.OutlineNode) sdd.OutlineNode {
		return sdd.OutlineNode{Card: sdd.Card{Title: title, Body: body}, Children: children}
	}
	deep := node("h6", "six", node("h7", "capped"))
	tree := []sdd.OutlineNode{node("Root", "Idea.\n", node("A", "", node("A1", "line 1\nline 2", node("h4", "", node("h5", "", deep)))), node("B", "b body"))}
	want := "# Root\n\nIdea.\n\n## A\n\n### A1\n\nline 1\nline 2\n\n#### h4\n\n##### h5\n\n###### h6\n\nsix\n\n###### h7\n\ncapped\n\n## B\n\nb body\n"
	if got := engine.Compile(tree); got != want {
		t.Fatalf("Compile =\n%s\nwant\n%s", got, want)
	}
	if got := engine.Compile(nil); got != "" {
		t.Fatalf("empty tree = %q", got)
	}
}
