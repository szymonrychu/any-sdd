package storetest

import (
	"errors"
	"testing"

	"github.com/szymonrychu/any-sdd/internal/sdd"
	"github.com/szymonrychu/any-sdd/internal/store"
)

func decisionRetire(t *testing.T, s *store.Store) {
	ctx := t.Context()
	sp := mkSpec(t, s, tenantA, "retire")
	var a, b, c sdd.Decision
	write(t, s, func(tx *store.Tx) (err error) {
		in := sdd.DecisionInput{Question: "q", Options: []string{"x", "y"}, Recommended: -1, Chosen: -1, Note: "context"}
		if a, err = tx.InsertDecision(ctx, tenantA, sp.ID, 0, in, "alice"); err != nil {
			return err
		}
		if b, err = tx.InsertDecision(ctx, tenantA, sp.ID, 0, in, "alice"); err != nil {
			return err
		}
		c, err = tx.InsertDecision(ctx, tenantA, sp.ID, 0, in, "alice")
		return err
	})
	if a.ReplacedBy != 0 || a.Withdrawn || !a.Open() {
		t.Fatalf("new decision = %+v", a)
	}
	write(t, s, func(tx *store.Tx) error {
		if err := tx.RetireDecision(ctx, tenantA, a.ID, b.ID, ""); err != nil {
			return err
		}
		return tx.RetireDecision(ctx, tenantA, c.ID, 0, "no longer asked")
	})
	err := s.Tx(ctx, func(tx *store.Tx) error {
		got, err := tx.ListDecisions(ctx, tenantA, sp.ID)
		if err != nil {
			return err
		}
		if len(got) != 3 || got[0].ReplacedBy != b.ID || got[0].Withdrawn || got[0].Note != "context" || got[0].Open() {
			t.Errorf("replaced decision = %+v", got[0])
		}
		if !got[1].Open() {
			t.Errorf("untouched decision = %+v", got[1])
		}
		if !got[2].Withdrawn || got[2].ReplacedBy != 0 || got[2].Note != "no longer asked" || got[2].Open() {
			t.Errorf("withdrawn decision = %+v", got[2])
		}
		if err := tx.RetireDecision(ctx, tenantB, a.ID, 0, ""); !errors.Is(err, sdd.ErrNotFound) {
			t.Errorf("retiring another tenant's decision: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func decisionParentLink(t *testing.T, s *store.Store) {
	ctx := t.Context()
	sp := mkSpec(t, s, tenantA, "parentlink")
	in := sdd.DecisionInput{Question: "q", Options: []string{"x", "y"}, Recommended: -1, Chosen: -1}
	var child sdd.Decision
	write(t, s, func(tx *store.Tx) error {
		parent, err := tx.InsertDecision(ctx, tenantA, sp.ID, 0, in, "alice")
		if err != nil {
			return err
		}
		child, err = tx.InsertDecisionUnder(ctx, tenantA, sp.ID, 0, in, store.DecisionLink{Parent: parent.ID, ParentOption: 2}, "alice")
		return err
	})
	if child.Parent == 0 || child.ParentOption != 2 || len(child.OptionIDs) != 2 || child.OptionIDs[0] != 1 || child.OptionIDs[1] != 2 {
		t.Errorf("child = %+v", child)
	}
}

func decisionSetOptions(t *testing.T, s *store.Store) {
	ctx := t.Context()
	sp := mkSpec(t, s, tenantA, "setoptions")
	in := sdd.DecisionInput{Question: "q", Options: []string{"x", "y"}, Recommended: 0, Chosen: -1}
	var d sdd.Decision
	write(t, s, func(tx *store.Tx) (err error) {
		d, err = tx.InsertDecision(ctx, tenantA, sp.ID, 0, in, "alice")
		return err
	})
	var got sdd.Decision
	write(t, s, func(tx *store.Tx) error {
		if err := tx.SetDecisionOptions(ctx, tenantA, d.ID, []string{"z", "y"}, []int{3, 2}, -1, 1, ""); err != nil {
			return err
		}
		if err := tx.SetDecisionOptions(ctx, tenantB, d.ID, []string{"a", "b"}, []int{1, 2}, 0, 0, ""); !errors.Is(err, sdd.ErrNotFound) {
			t.Errorf("another tenant's decision: %v", err)
		}
		var err error
		got, err = tx.GetDecision(ctx, tenantA, d.ID)
		return err
	})
	if len(got.Options) != 2 || got.Options[0] != "z" || got.OptionIDs[0] != 3 || got.OptionIDs[1] != 2 || got.Recommended != -1 || got.Chosen != 1 {
		t.Errorf("decision = %+v", got)
	}
}
