package storetest

import (
	"slices"
	"testing"
	"time"

	"github.com/szymonrychu/any-sdd/internal/sdd"
	"github.com/szymonrychu/any-sdd/internal/store"
)

func eventsAfterAndBefore(t *testing.T, s *store.Store) {
	ctx := t.Context()
	one, two := mkSpec(t, s, tenantA, "one"), mkSpec(t, s, tenantA, "two")
	other := mkSpec(t, s, tenantB, "other")
	tk := mkTask(t, s, tenantA, one.ID, sdd.TaskInput{Title: "t"})
	appendEv := func(tenant sdd.TenantID, spec sdd.SpecID, entity sdd.Ref, kind sdd.EventKind) {
		write(t, s, func(tx *store.Tx) error {
			_, err := tx.AppendEvent(ctx, tenant, spec, sdd.Event{Entity: entity, Kind: kind, Actor: "alice",
				Detail: map[string]string{"k": string(kind)}})
			return err
		})
	}
	appendEv(tenantA, one.ID, one.Ref(), sdd.EvSpecCreated)
	appendEv(tenantB, other.ID, other.Ref(), sdd.EvSpecCreated)
	appendEv(tenantA, one.ID, tk.Ref(), sdd.EvTaskCreated)
	appendEv(tenantA, two.ID, two.Ref(), sdd.EvSpecCreated)

	var all []sdd.Event
	read(t, s, func(tx *store.Tx) (err error) {
		all, err = tx.Events(ctx, tenantA, store.EventQuery{})
		return err
	})
	if len(all) != 3 || all[0].Spec != "one" || all[0].Kind != sdd.EvSpecCreated || all[0].Detail["k"] != "spec_created" ||
		all[0].Actor != "alice" || all[0].At.IsZero() || all[1].Entity != tk.Ref() || all[2].Spec != "two" ||
		all[0].Seq >= all[1].Seq || all[1].Seq >= all[2].Seq {
		t.Fatalf("all events: %+v", all)
	}
	last := all[2]
	seqs := func(l []sdd.Event) (out []int64) {
		for _, e := range l {
			out = append(out, e.Seq)
		}
		return out
	}
	read(t, s, func(tx *store.Tx) error {
		for name, tc := range map[string]struct {
			q    store.EventQuery
			want []int64
		}{
			"after":           {store.EventQuery{After: all[0].Seq}, []int64{all[1].Seq, all[2].Seq}},
			"limit":           {store.EventQuery{Limit: 2}, []int64{all[0].Seq, all[1].Seq}},
			"spec":            {store.EventQuery{SpecID: one.ID}, []int64{all[0].Seq, all[1].Seq}},
			"task":            {store.EventQuery{Task: tk.ID}, []int64{all[1].Seq}},
			"before excludes": {store.EventQuery{Before: last.At}, nil},
			"before includes": {store.EventQuery{Before: last.At.Add(time.Millisecond)}, seqs(all)},
			"before past":     {store.EventQuery{Before: time.Now().Add(-time.Hour)}, nil},
		} {
			l, err := tx.Events(ctx, tenantA, tc.q)
			if err != nil {
				return err
			}
			// "before excludes" may still list events committed in an earlier millisecond.
			got := seqs(l)
			if name == "before excludes" {
				for _, seq := range got {
					if seq == last.Seq {
						t.Errorf("%s: %v includes the event at the bound", name, got)
					}
				}
				continue
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("%s: %v, want %v", name, got, tc.want)
			}
		}
		return nil
	})
}

func ragCursorUpsert(t *testing.T, s *store.Store) {
	ctx := t.Context()
	write(t, s, func(tx *store.Tx) error {
		if seq, err := tx.RAGCursor(ctx, tenantA); seq != 0 || err != nil {
			t.Errorf("unset cursor: %d %v, want 0", seq, err)
		}
		if err := tx.SetRAGCursor(ctx, tenantA, 5); err != nil {
			return err
		}
		if err := tx.SetRAGCursor(ctx, tenantA, 9); err != nil {
			return err
		}
		return tx.SetRAGCursor(ctx, tenantB, 1)
	})
	read(t, s, func(tx *store.Tx) error {
		if seq, err := tx.RAGCursor(ctx, tenantA); seq != 9 || err != nil {
			t.Errorf("cursor A: %d %v, want 9", seq, err)
		}
		if seq, err := tx.RAGCursor(ctx, tenantB); seq != 1 || err != nil {
			t.Errorf("cursor B: %d %v, want 1", seq, err)
		}
		return nil
	})
}
