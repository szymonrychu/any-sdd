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
	err := e.st.Tx(t.Context(), func(tx *store.Tx) error { return tx.FailSubscription(t.Context(), "a", id, msg) })
	if err != nil {
		t.Fatal(err)
	}
}
