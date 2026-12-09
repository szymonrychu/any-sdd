package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

const edgeSelect = `SELECT from_type, from_id, relation, to_type, to_id FROM edges WHERE tenant_id = ?`

const edgeOrder = ` ORDER BY from_type, from_id, relation, to_type, to_id`

func scanEdge(r scanner) (sdd.Edge, error) {
	var e sdd.Edge
	err := r.Scan(&e.From.Type, &e.From.ID, &e.Relation, &e.To.Type, &e.To.ID)
	return e, err
}

// InsertEdge adds e. An edge closing a cycle among the tenant's edges of its
// relation is sdd.ErrConflict; a duplicate is sdd.ErrExists. Endpoints are the
// engine's to check. On Postgres, inserts of one tenant and relation take a
// transaction advisory lock first, so two concurrent inserts cannot each miss
// the other's half of a cycle under READ COMMITTED; SQLite has one writer.
func (tx *Tx) InsertEdge(ctx context.Context, t sdd.TenantID, e sdd.Edge, by string) error {
	if tx.pg {
		if _, err := tx.exec(ctx, `SELECT pg_advisory_xact_lock(hashtext(?), hashtext(?))`, t, e.Relation); err != nil {
			return err
		}
	}
	edges, err := tx.EdgesOf(ctx, t, e.Relation)
	if err != nil {
		return err
	}
	if sdd.HasCycle(edges, e) {
		return fmt.Errorf("%w: %s %s %s closes a cycle", sdd.ErrConflict, e.From, e.Relation, e.To)
	}
	_, err = tx.exec(ctx, `INSERT INTO edges (tenant_id, from_type, from_id, relation, to_type, to_id, created_by)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, t, e.From.Type, e.From.ID, e.Relation, e.To.Type, e.To.ID, by)
	if isUnique(err) {
		return sdd.ErrExists
	}
	return err
}

// DeleteEdge removes e; false when it does not exist.
func (tx *Tx) DeleteEdge(ctx context.Context, t sdd.TenantID, e sdd.Edge) (bool, error) {
	n, err := tx.exec(ctx, `DELETE FROM edges WHERE tenant_id = ? AND from_type = ? AND from_id = ?
		AND relation = ? AND to_type = ? AND to_id = ?`, t, e.From.Type, e.From.ID, e.Relation, e.To.Type, e.To.ID)
	return n == 1, err
}

// EdgesTouching returns the edges whose from or to is one of refs.
func (tx *Tx) EdgesTouching(ctx context.Context, t sdd.TenantID, refs []sdd.Ref) ([]sdd.Edge, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	from, fromArgs := refsIn("from", refs)
	to, toArgs := refsIn("to", refs)
	args := append(append([]any{t}, fromArgs...), toArgs...)
	return collect(ctx, tx, scanEdge, edgeSelect+` AND (`+from+` OR `+to+`)`+edgeOrder, args...)
}

// EdgesOf returns every edge of rel in the tenant.
func (tx *Tx) EdgesOf(ctx context.Context, t sdd.TenantID, rel sdd.Relation) ([]sdd.Edge, error) {
	return collect(ctx, tx, scanEdge, edgeSelect+` AND relation = ?`+edgeOrder, t, rel)
}

// Statuses returns the status of each ref in the tenant; missing refs are absent.
func (tx *Tx) Statuses(ctx context.Context, t sdd.TenantID, refs []sdd.Ref) (map[sdd.Ref]string, error) {
	return tx.nodeColumn(ctx, t, refs, "status")
}

// Titles returns the title of each ref in the tenant; missing refs are absent.
func (tx *Tx) Titles(ctx context.Context, t sdd.TenantID, refs []sdd.Ref) (map[sdd.Ref]string, error) {
	return tx.nodeColumn(ctx, t, refs, "title")
}

var nodeTables = map[sdd.NodeType]string{sdd.NodeSpec: "specs", sdd.NodeTask: "tasks"}

func (tx *Tx) nodeColumn(ctx context.Context, t sdd.TenantID, refs []sdd.Ref, col string) (map[sdd.Ref]string, error) {
	out := map[sdd.Ref]string{}
	for typ, ids := range idsByType(refs) {
		type kv struct {
			id int64
			v  string
		}
		rows, err := collect(ctx, tx, func(r scanner) (kv, error) {
			var x kv
			err := r.Scan(&x.id, &x.v)
			return x, err
		}, `SELECT id, `+col+` FROM `+nodeTables[typ]+` WHERE tenant_id = ? AND id IN (`+marks(len(ids))+`)`,
			append([]any{t}, ids...)...)
		if err != nil {
			return nil, err
		}
		for _, x := range rows {
			out[sdd.Ref{Type: typ, ID: x.id}] = x.v
		}
	}
	return out, nil
}

// idsByType groups the ids of refs by node type.
func idsByType(refs []sdd.Ref) map[sdd.NodeType][]any {
	out := map[sdd.NodeType][]any{}
	for _, r := range refs {
		out[r.Type] = append(out[r.Type], r.ID)
	}
	return out
}

// refsIn is the condition "the <end>_type/<end>_id pair is one of refs" and its arguments.
func refsIn(end string, refs []sdd.Ref) (string, []any) {
	var conds []string
	var args []any
	for typ, ids := range idsByType(refs) {
		conds = append(conds, `(`+end+`_type = ? AND `+end+`_id IN (`+marks(len(ids))+`))`)
		args = append(append(args, typ), ids...)
	}
	return `(` + strings.Join(conds, ` OR `) + `)`, args
}

func marks(n int) string { return strings.TrimSuffix(strings.Repeat("?, ", n), ", ") }
