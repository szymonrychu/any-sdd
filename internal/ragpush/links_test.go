package ragpush_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func TestRAGMarkersBecomeDerivedFromLinks(t *testing.T) {
	f := newFixture(t)
	f.rag.seed("research", "a.md", "")
	f.rag.seed("research", "b.md", "")
	f.spec("alpha")
	ctx := t.Context()
	card, err := f.svc.AddCard(ctx, f.p, "alpha", sdd.CardInput{Kind: sdd.DocPlan, Title: "Plan",
		Body: "See [[rag:research/a.md]], [[rag:research/b.md]] and [[rag:research/missing.md]].\n"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.pushOnce(); err != nil {
		t.Fatalf("a missing target failed the pass: %v", err)
	}
	from := "sdd/specs/alpha/plan/card-1.md>"
	if got, want := f.rag.linkSet(), []string{from + "research/a.md", from + "research/b.md"}; !slices.Equal(got, want) {
		t.Errorf("links %v, want %v", got, want)
	}
	body := f.rag.uploads()[0].files["specs/alpha/plan/card-1.md"]
	if want := "[research/a.md](" + f.rag.URL + "/documents/research/a.md)"; !strings.Contains(body, want) {
		t.Errorf("card %q lacks %q", body, want)
	}

	if _, err := f.svc.UpdateCard(ctx, f.p, "alpha", card.ID, sdd.CardPatch{Body: new("See [[rag:research/a.md]].\n")}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pushOnce(); err != nil {
		t.Fatal(err)
	}
	if got, want := f.rag.linkSet(), []string{from + "research/a.md"}; !slices.Equal(got, want) {
		t.Errorf("after removing a marker: links %v, want %v", got, want)
	}
}
