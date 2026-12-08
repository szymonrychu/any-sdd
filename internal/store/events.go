package store

import (
	"context"
	"encoding/json"
	"time"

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

// EventQuery narrows Events; zero values mean any (Before: no time bound, Limit: all).
type EventQuery struct {
	SpecID sdd.SpecID
	Task   sdd.TaskID
	After  int64     // seq strictly greater
	Limit  int       // at most this many
	Before time.Time // at strictly earlier
}

// Events returns the tenant's events matching q in ascending seq, with the spec name.
func (tx *Tx) Events(ctx context.Context, t sdd.TenantID, q EventQuery) ([]sdd.Event, error) {
	stmt := `SELECT e.seq, s.name, e.entity_type, e.entity_id, e.kind, e.actor, e.at, e.detail FROM events e
		JOIN specs s ON s.tenant_id = e.tenant_id AND s.id = e.spec_id
		WHERE e.tenant_id = ? AND e.seq > ? AND (? = 0 OR e.spec_id = ?)
		AND (? = 0 OR (e.entity_type = 'task' AND e.entity_id = ?))`
	args := []any{t, q.After, q.SpecID, q.SpecID, q.Task, q.Task}
	if !q.Before.IsZero() {
		stmt, args = stmt+` AND e.at < ?`, append(args, tx.timeArg(q.Before))
	}
	stmt += ` ORDER BY e.seq`
	if q.Limit > 0 {
		stmt, args = stmt+` LIMIT ?`, append(args, q.Limit)
	}
	return collect(ctx, tx, func(r scanner) (sdd.Event, error) {
		var e sdd.Event
		var detail string
		if err := r.Scan(&e.Seq, &e.Spec, &e.Entity.Type, &e.Entity.ID, &e.Kind, &e.Actor, ts{&e.At}, &detail); err != nil {
			return e, err
		}
		return e, json.Unmarshal([]byte(detail), &e.Detail)
	}, stmt, args...)
}

// timeArg is a time comparable with stored timestamps: SQLite's {now} text, or a Postgres timestamptz.
func (tx *Tx) timeArg(v time.Time) any {
	if tx.pg {
		return v
	}
	return v.UTC().Format("2006-01-02T15:04:05.000Z")
}
