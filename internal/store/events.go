package store

import (
	"context"
	"encoding/json"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// AppendEvent appends e (Entity, Kind, Actor, Detail) to the spec's history and
// returns its sequence number; the time is the database's.
func (tx *Tx) AppendEvent(ctx context.Context, t sdd.TenantID, id sdd.SpecID, e sdd.Event) (int64, error) {
	detail, err := json.Marshal(e.Detail)
	if err != nil {
		return 0, err
	}
	var seq int64
	err = tx.row(ctx, `INSERT INTO events (tenant_id, spec_id, entity_type, entity_id, kind, actor, detail)
		VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING seq`,
		t, id, e.Entity.Type, e.Entity.ID, e.Kind, e.Actor, string(detail)).Scan(&seq)
	return seq, err
}
