package engine

import (
	"context"
	"time"

	"github.com/szymonrychu/any-sdd/internal/sdd"
	"github.com/szymonrychu/any-sdd/internal/store"
)

// settleWindow holds back fresh events: events.at is the transaction start on
// Postgres, so it must exceed the longest engine transaction.
const settleWindow = 10 * time.Second

// RAGCursor returns the last event seq pushed to any-rag for tenant t. It is a
// trusted worker API: no principal or role check, and never exposed through
// sdd.Service.
func (e *Engine) RAGCursor(ctx context.Context, t sdd.TenantID) (seq int64, err error) {
	err = e.st.Read(ctx, func(tx *store.Tx) error {
		seq, err = tx.RAGCursor(ctx, t)
		return err
	})
	return seq, err
}

// SetRAGCursor stores the last event seq pushed to any-rag for tenant t. It is
// a trusted worker API: no principal or role check, and never exposed through
// sdd.Service.
func (e *Engine) SetRAGCursor(ctx context.Context, t sdd.TenantID, seq int64) error {
	return e.st.Tx(ctx, func(tx *store.Tx) error { return tx.SetRAGCursor(ctx, t, seq) })
}

// PendingEvents returns at most limit events after seq that are older than
// the settle window, so a Postgres transaction holding a lower seq that
// commits late is not skipped. It is a trusted worker API: no principal or
// role check, and never exposed through sdd.Service.
func (e *Engine) PendingEvents(ctx context.Context, t sdd.TenantID, after int64, limit int) (out []sdd.Event, err error) {
	err = e.st.Read(ctx, func(tx *store.Tx) error {
		out, err = tx.Events(ctx, t, store.EventQuery{After: after, Limit: limit, Before: e.now().Add(-settleWindow)})
		return err
	})
	return out, err
}
