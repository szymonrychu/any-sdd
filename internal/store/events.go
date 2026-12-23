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

// EventQuery narrows Events; zero values mean any (Limit: all).
type EventQuery struct {
	SpecID sdd.SpecID
	Task   sdd.TaskID
	After  int64 // seq strictly greater
	Until  int64 // seq at most
	Kind   sdd.EventKind
	Limit  int // at most this many
}

// Events returns the tenant's events matching q in ascending seq, with the spec name.
func (tx *Tx) Events(ctx context.Context, t sdd.TenantID, q EventQuery) ([]sdd.Event, error) {
	stmt := `SELECT e.seq, s.name, e.entity_type, e.entity_id, e.kind, e.actor, e.at, e.detail FROM events e
		JOIN specs s ON s.tenant_id = e.tenant_id AND s.id = e.spec_id
		WHERE e.tenant_id = ? AND e.seq > ? AND (? = 0 OR e.spec_id = ?)
		AND (? = 0 OR (e.entity_type = 'task' AND e.entity_id = ?))
		AND (? = 0 OR e.seq <= ?) AND (? = '' OR e.kind = ?)`
	args := []any{t, q.After, q.SpecID, q.SpecID, q.Task, q.Task, q.Until, q.Until, q.Kind, q.Kind}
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

// AgentStartedTask reports whether agent has moved a task of the spec to in_progress.
func (tx *Tx) AgentStartedTask(ctx context.Context, t sdd.TenantID, id sdd.SpecID, agent string) (bool, error) {
	evs, err := tx.Events(ctx, t, EventQuery{SpecID: id})
	if err != nil {
		return false, err
	}
	for _, e := range evs {
		if e.Kind == sdd.EvTaskStatus && e.Detail["to"] == string(sdd.TaskInProgress) && e.Detail["agent"] == agent {
			return true, nil
		}
	}
	return false, nil
}
