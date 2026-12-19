package engine_test

import (
	"strings"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/engine"
	"github.com/szymonrychu/any-sdd/internal/sdd"
)

func specOrder(t *testing.T, e *engine.Engine) string {
	t.Helper()
	var out []string
	for i, s := range must(e.ListSpecs(t.Context(), writer, sdd.SpecFilter{})) {
		if s.Priority != i+1 {
			t.Fatalf("spec %s has priority %d, want %d", s.Name, s.Priority, i+1)
		}
		out = append(out, s.Name)
	}
	return strings.Join(out, " ")
}

func abc(t *testing.T) *engine.Engine {
	t.Helper()
	e, _ := newEngine(t)
	for _, n := range []string{"a", "b", "c"} {
		must(e.CreateSpec(t.Context(), writer, sdd.SpecInput{Name: n, Title: n}))
	}
	return e
}

func TestMoveSpecRenumbers(t *testing.T) {
	cases := []struct {
		name, spec, rel string
		before          bool
		want            string
	}{
		{"last before first", "c", "a", true, "c a b"},
		{"first after second", "a", "b", false, "b a c"},
		{"first before last", "a", "c", true, "b a c"},
		{"first after last", "a", "c", false, "b c a"},
		{"last after first", "c", "a", false, "a c b"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := abc(t)
			moved := must(e.MoveSpec(t.Context(), writer, c.spec, c.rel, c.before))
			if got := specOrder(t, e); got != c.want {
				t.Fatalf("order = %s, want %s", got, c.want)
			}
			if moved.Name != c.spec {
				t.Fatalf("returned %s, want %s", moved.Name, c.spec)
			}
		})
	}
}

func TestMoveSpecRecordsOneEvent(t *testing.T) {
	e := abc(t)
	ctx := t.Context()
	must(e.MoveSpec(ctx, writer, "c", "a", true))
	must(e.MoveSpec(ctx, writer, "c", "a", true))
	var moves []sdd.Event
	for _, ev := range must(e.History(ctx, writer, sdd.HistoryFilter{Spec: "c"})) {
		if ev.Kind == sdd.EvSpecMoved {
			moves = append(moves, ev)
		}
	}
	if len(moves) != 1 {
		t.Fatalf("%d spec_moved events, want 1 (the second move changes nothing)", len(moves))
	}
	d := moves[0].Detail
	if d["from"] != "3" || d["to"] != "1" || d["relative_to"] != "a" || d["position"] != "before" {
		t.Fatalf("detail = %v", d)
	}
}

func TestMoveSpecRefusals(t *testing.T) {
	e := abc(t)
	ctx := t.Context()
	other := who("o", "w")
	must(e.CreateSpec(ctx, other, sdd.SpecInput{Name: "z", Title: "z"}))

	_, err := e.MoveSpec(ctx, writer, "a", "a", true)
	wantErr(t, err, sdd.ErrInvalid)
	_, err = e.MoveSpec(ctx, writer, "a", "z", true)
	wantErr(t, err, sdd.ErrNotFound)
	_, err = e.MoveSpec(ctx, who(tenantA, "r"), "c", "a", true)
	wantErr(t, err, sdd.ErrForbidden)
	if got := specOrder(t, e); got != "a b c" {
		t.Fatalf("refused moves changed the order to %s", got)
	}
}

func TestStatusChangeKeepsSpecRank(t *testing.T) {
	e := abc(t)
	ctx := t.Context()
	must(e.MoveSpec(ctx, writer, "c", "a", true))
	must(e.UpdateSpec(ctx, writer, "c", status(sdd.SpecArchived)))
	if got := specOrder(t, e); got != "c a b" {
		t.Fatalf("order after status change = %s, want c a b", got)
	}
}
