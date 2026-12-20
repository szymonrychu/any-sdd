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

// PendingEvents returns at most limit events after seq, in seq order, up to
// the first one inside the settle window, so a Postgres transaction holding a
// lower seq that commits late is not skipped and a fresh lower seq is never
// passed by an older-looking higher one. It is a trusted worker API: no
// principal or role check, and never exposed through sdd.Service.
func (e *Engine) PendingEvents(ctx context.Context, t sdd.TenantID, after int64, limit int) (out []sdd.Event, err error) {
	err = e.st.Read(ctx, func(tx *store.Tx) error {
		out, err = tx.Events(ctx, t, store.EventQuery{After: after, Limit: limit})
		return err
	})
	return e.settled(out), err
}

// settled keeps the events before the first one inside the settle window.
func (e *Engine) settled(events []sdd.Event) []sdd.Event {
	cutoff := e.now().Add(-settleWindow)
	for i, ev := range events {
		if !ev.At.Before(cutoff) {
			return events[:i]
		}
	}
	return events
}

// RAGComments returns the comments on the spec and its tasks in one read,
// oldest first. It is a trusted worker API: no principal or role check, and
// never exposed through sdd.Service.
func (e *Engine) RAGComments(ctx context.Context, t sdd.TenantID, specName string) (out []sdd.Comment, err error) {
	err = e.st.Read(ctx, func(tx *store.Tx) error {
		s, err := spec(ctx, tx, t, specName)
		if err != nil {
			return err
		}
		out, err = tx.SpecComments(ctx, t, s.ID)
		return err
	})
	return out, err
}
