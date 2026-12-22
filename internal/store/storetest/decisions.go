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

func subscriptionOrigin(t *testing.T, s *store.Store) {
	ctx := t.Context()
	sp := mkSpec(t, s, tenantA, "origin")
	up := func(session, origin string, level int, cursor int64) sdd.Subscription {
		t.Helper()
		var u sdd.Subscription
		write(t, s, func(tx *store.Tx) (err error) {
			u, err = tx.UpsertSubscription(ctx, tenantA, sp.ID, "kagent/x", session, origin, level, cursor, "alice")
			return err
		})
		return u
	}
	if u := up("s1", sdd.OriginReview, sdd.LevelWatch, 3); u.Origin != sdd.OriginReview || u.Session != "s1" || u.Cursor != 3 {
		t.Fatalf("review insert = %+v", u)
	}
	if u := up("s2", sdd.OriginReview, sdd.LevelDelivery, 9); u.Origin != sdd.OriginReview || u.Session != "s1" || u.Level != sdd.LevelWatch || u.Cursor != 3 {
		t.Errorf("review upsert on an active subscription changed it: %+v", u)
	}
	if u := up("s3", "", sdd.LevelWork, 9); u.Origin != "" || u.Session != "s3" || u.Level != sdd.LevelWork || u.Cursor != 3 {
		t.Errorf("real subscribe after review = %+v", u)
	}
	if u := up("s4", sdd.OriginReview, sdd.LevelWatch, 9); u.Origin != "" || u.Session != "s3" || u.Level != sdd.LevelWork {
		t.Errorf("review upsert over a real subscription = %+v", u)
	}
	write(t, s, func(tx *store.Tx) error {
		u, err := tx.SubscriptionOf(ctx, tenantA, sp.ID, "kagent/x")
		if err != nil {
			return err
		}
		return tx.EndSubscription(ctx, tenantA, u.ID)
	})
	if u := up("s5", sdd.OriginReview, sdd.LevelWatch, 9); u.Origin != sdd.OriginReview || u.State != sdd.SubActive || u.Session != "s5" || u.Level != sdd.LevelWatch || u.Cursor != 9 {
		t.Errorf("review upsert on an ended subscription = %+v", u)
	}
	write(t, s, func(tx *store.Tx) error {
		u, err := tx.SubscriptionOf(ctx, tenantA, sp.ID, "kagent/x")
		if err != nil {
			return err
		}
		return tx.FailSubscription(ctx, tenantA, u.ID, "boom")
	})
	if u := up("s6", sdd.OriginReview, sdd.LevelWork, 12); u.State != sdd.SubActive || u.LastError != "" || u.Session != "s6" || u.Cursor != 9 {
		t.Errorf("review upsert on a failed subscription = %+v", u)
	}
}

func subscriptionWokeTo(t *testing.T, s *store.Store) {
	ctx := t.Context()
	sp := mkSpec(t, s, tenantA, "woketo")
	var u sdd.Subscription
	write(t, s, func(tx *store.Tx) (err error) {
		u, err = tx.UpsertSubscription(ctx, tenantA, sp.ID, "kagent/x", "s1", "", sdd.LevelWork, 2, "alice")
		return err
	})
	if u.WokeTo != 0 {
		t.Fatalf("new subscription woke_to = %d", u.WokeTo)
	}
	// A skipped batch moves the cursor only.
	write(t, s, func(tx *store.Tx) error {
		ok, err := tx.AdvanceCursor(ctx, tenantA, u.ID, 2, 5)
		if err != nil || !ok {
			t.Fatalf("advance = %v, %v", ok, err)
		}
		return nil
	})
	finish := func(from, to int64) sdd.Subscription {
		t.Helper()
		var got sdd.Subscription
		write(t, s, func(tx *store.Tx) error {
			if ok, err := tx.StartBatch(ctx, tenantA, u.ID, from, to); err != nil || !ok {
				t.Fatalf("start = %v, %v", ok, err)
			}
			if ok, err := tx.FinishBatch(ctx, tenantA, u.ID, to, "s1", "s1"); err != nil || !ok {
				t.Fatalf("finish = %v, %v", ok, err)
			}
			var err error
			got, err = tx.GetSubscription(ctx, tenantA, u.ID)
			return err
		})
		return got
	}
	if got := finish(5, 9); got.WokeTo != 9 || got.Cursor != 9 {
		t.Errorf("after a delivered batch = %+v", got)
	}
	write(t, s, func(tx *store.Tx) error {
		if ok, err := tx.AdvanceCursor(ctx, tenantA, u.ID, 9, 12); err != nil || !ok {
			t.Fatalf("advance = %v, %v", ok, err)
		}
		got, err := tx.GetSubscription(ctx, tenantA, u.ID)
		if err == nil && (got.WokeTo != 9 || got.Cursor != 12) {
			t.Errorf("a skipped batch changed woke_to: %+v", got)
		}
		return err
	})
	write(t, s, func(tx *store.Tx) error { return tx.FailSubscription(ctx, tenantA, u.ID, "boom") })
	write(t, s, func(tx *store.Tx) error {
		got, err := tx.UpsertSubscription(ctx, tenantA, sp.ID, "kagent/x", "s2", "", sdd.LevelWork, 20, "alice")
		if err == nil && got.WokeTo != 9 {
			t.Errorf("restart of a failed subscription lost woke_to: %+v", got)
		}
		return err
	})
	write(t, s, func(tx *store.Tx) error { return tx.EndSubscription(ctx, tenantA, u.ID) })
	write(t, s, func(tx *store.Tx) error {
		got, err := tx.UpsertSubscription(ctx, tenantA, sp.ID, "kagent/x", "s3", "", sdd.LevelWork, 20, "alice")
		if err == nil && (got.WokeTo != 0 || got.Cursor != 20) {
			t.Errorf("restart of an ended subscription = %+v", got)
		}
		return err
	})
}
