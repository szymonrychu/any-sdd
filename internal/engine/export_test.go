package engine

import (
	"context"
	"testing"
	"time"

	"github.com/szymonrychu/any-sdd/internal/sdd"
	"github.com/szymonrychu/any-sdd/internal/store"
)

// SetStatusFrom moves task t (as observed earlier) to to in one transaction,
// so a stale observed status reaches the guarded store update.
func SetStatusFrom(ctx context.Context, e *Engine, p sdd.Principal, t sdd.Task, to sdd.TaskStatus) error {
	return e.st.Tx(ctx, func(tx *store.Tx) error {
		s, err := tx.SpecByName(ctx, p.TenantID, t.Spec)
		if err != nil {
			return err
		}
		return setTaskStatus(ctx, tx, p, s, t, to)
	})
}

// SetNow replaces the engine clock used by the settle window.
func SetNow(e *Engine, now func() time.Time) { e.now = now }

// MarkFailed puts subscription id of tenant a into the failed state with msg.
func MarkFailed(t testing.TB, e *Engine, id int64, msg string) {
	t.Helper()
	if err := e.FailSubscription(t.Context(), "a", id, msg); err != nil {
		t.Fatal(err)
	}
}

// StoreLabels writes labels onto spec without validation, as an older
// version could have stored them (tenant a).
func StoreLabels(ctx context.Context, e *Engine, spec string, labels []string) error {
	return e.st.Tx(ctx, func(tx *store.Tx) error {
		s, err := tx.SpecByName(ctx, "a", spec)
		if err != nil {
			return err
		}
		return tx.UpdateSpecFields(ctx, "a", s.ID, nil, &labels)
	})
}
