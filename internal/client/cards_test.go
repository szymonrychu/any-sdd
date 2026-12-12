package client_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/api"
	"github.com/szymonrychu/any-sdd/internal/client"
	"github.com/szymonrychu/any-sdd/internal/config"
	"github.com/szymonrychu/any-sdd/internal/engine"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// realServe serves a real engine through the api and returns a client for it
// with a spec "s" already created.
func realServe(t *testing.T) *client.Service {
	t.Helper()
	cfg := config.Default()
	cfg.Database = config.Database{Driver: "sqlite", URL: "file:" + filepath.Join(t.TempDir(), "sdd.db")}
	e, err := engine.New(context.Background(), &cfg, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Close() })
	ts := httptest.NewServer(api.New(api.Options{Service: e, Auth: api.Local(e.LocalPrincipal())}).Handler())
	t.Cleanup(ts.Close)
	c, err := client.New(ts.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateSpec(t.Context(), sdd.Principal{}, sdd.SpecInput{Name: "s", Title: "S"}); err != nil {
		t.Fatal(err)
	}
	return c
}

func titles(ns []sdd.OutlineNode) string {
	var parts []string
	for _, n := range ns {
		s := n.Title
		if len(n.Children) > 0 {
			s += "(" + titles(n.Children) + ")"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, " ")
}

// must returns v, or panics on err (which fails the running test).
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestCardEditsRoundTrip(t *testing.T) {
	ctx, none, c := t.Context(), sdd.Principal{}, realServe(t)
	key := sdd.CardKey{Kind: sdd.DocPlan}
	root := must(c.AddCard(ctx, none, "s", sdd.CardInput{Kind: sdd.DocPlan, Title: "root"}))
	a := must(c.AddCard(ctx, none, "s", sdd.CardInput{Kind: sdd.DocPlan, Parent: root.ID, Title: "a", Body: "hello world"}))
	b := must(c.AddCard(ctx, none, "s", sdd.CardInput{Kind: sdd.DocPlan, Parent: root.ID, Position: 1, Title: "b"}))
	title := "A"
	if got := must(c.UpdateCard(ctx, none, "s", a.ID, sdd.CardPatch{Title: &title})); got.Title != "A" {
		t.Fatalf("update title %q", got.Title)
	}
	tail := must(c.SplitCard(ctx, none, "s", a.ID, 5, "tail"))
	if tail.Body != " world" {
		t.Fatalf("split tail body %q", tail.Body)
	}
	if got := must(c.JoinCard(ctx, none, "s", tail.ID)); got.ID != a.ID || !strings.Contains(got.Body, "hello") {
		t.Fatalf("join returned %+v", got)
	}
	must(c.MoveCard(ctx, none, "s", b.ID, a.ID, 0))
	if got := titles(must(c.Outline(ctx, none, "s", key))); got != "root(A(b))" {
		t.Fatalf("outline %q", got)
	}
	if err := c.DeleteCard(ctx, none, "s", a.ID); err != nil {
		t.Fatal(err)
	}
	if got := titles(must(c.Outline(ctx, none, "s", key))); got != "root" {
		t.Fatalf("outline after delete %q", got)
	}
}

func TestCardTreeAndPublishRoundTrip(t *testing.T) {
	ctx, none, c := t.Context(), sdd.Principal{}, realServe(t)
	key := sdd.CardKey{Kind: sdd.DocResearch, Topic: "x"}
	if got := must(c.Outline(ctx, none, "s", key)); len(got) != 0 {
		t.Fatalf("empty tree outline %+v", got)
	}
	nodes := []sdd.CardNode{{Title: "root", Children: []sdd.CardNode{{Title: "one", Body: "1"}, {Title: "two", Body: "2"}}}}
	if got := must(c.AddCardTree(ctx, none, "s", key, 0, 0, nodes)); len(got) != 3 {
		t.Fatalf("tree added %d cards, want 3", len(got))
	}
	if got := titles(must(c.Outline(ctx, none, "s", key))); got != "root(one two)" {
		t.Fatalf("outline %q", got)
	}
	d := must(c.PublishOutline(ctx, none, "s", key, nil, "n"))
	if d.Kind != sdd.DocResearch || d.Topic != "x" || !strings.Contains(d.Body, "one") {
		t.Fatalf("published %+v", d)
	}
}

func TestCardErrorsKeepSentinels(t *testing.T) {
	ctx, none, c := t.Context(), sdd.Principal{}, realServe(t)
	if _, err := c.UpdateCard(ctx, none, "s", 99, sdd.CardPatch{Body: new(string)}); !errors.Is(err, sdd.ErrNotFound) {
		t.Fatalf("missing card err %v", err)
	}
	if _, err := c.PublishOutline(ctx, none, "s", sdd.CardKey{Kind: sdd.DocPlan}, nil, ""); !errors.Is(err, sdd.ErrInvalid) {
		t.Fatalf("empty tree publish err %v", err)
	}
}
