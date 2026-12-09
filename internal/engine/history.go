package engine

import (
	"context"

	"github.com/szymonrychu/any-sdd/internal/sdd"
	"github.com/szymonrychu/any-sdd/internal/store"
)

// History returns the tenant's events matching f in ascending seq.
func (e *Engine) History(ctx context.Context, p sdd.Principal, f sdd.HistoryFilter) (out []sdd.Event, err error) {
	err = e.read(ctx, p, sdd.RoleRead, func(tx *store.Tx) error {
		q := store.EventQuery{Task: f.Task, After: f.After, Limit: f.Limit}
		if f.Spec != "" {
			s, err := spec(ctx, tx, p.TenantID, f.Spec)
			if err != nil {
				return err
			}
			q.SpecID = s.ID
		}
		out, err = tx.Events(ctx, p.TenantID, q)
		return err
	})
	return out, err
}
