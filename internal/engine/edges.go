package engine

import (
	"context"
	"fmt"

	"github.com/szymonrychu/any-sdd/internal/sdd"
	"github.com/szymonrychu/any-sdd/internal/store"
)

// AddEdge links two nodes of the tenant; part_of stays within one spec, a
// cycle is sdd.ErrConflict and a duplicate sdd.ErrExists (both from the store).
func (e *Engine) AddEdge(ctx context.Context, p sdd.Principal, edge sdd.Edge) (sdd.Edge, error) {
	if err := e.allow(p, sdd.RoleWrite); err != nil {
		return edge, err
	}
	if err := edge.Validate(); err != nil {
		return edge, err
	}
	return edge, e.write(ctx, p, sdd.RoleWrite, func(tx *store.Tx) error {
		from, err := nodeSpec(ctx, tx, p.TenantID, edge.From)
		if err != nil {
			return err
		}
		to, err := nodeSpec(ctx, tx, p.TenantID, edge.To)
		if err != nil {
			return err
		}
		if edge.Relation == sdd.RelPartOf && from != to {
			return fmt.Errorf("%w: part_of links tasks of one spec", sdd.ErrInvalid)
		}
		return insertEdge(ctx, tx, p, from, edge)
	})
}

// RemoveEdge deletes an edge; a malformed one is sdd.ErrInvalid, a missing one sdd.ErrNotFound.
func (e *Engine) RemoveEdge(ctx context.Context, p sdd.Principal, edge sdd.Edge) error {
	if err := e.allow(p, sdd.RoleWrite); err != nil {
		return err
	}
	if err := edge.Validate(); err != nil {
		return err
	}
	return e.write(ctx, p, sdd.RoleWrite, func(tx *store.Tx) error {
		from, err := nodeSpec(ctx, tx, p.TenantID, edge.From)
		if err != nil {
			return err
		}
		ok, err := tx.DeleteEdge(ctx, p.TenantID, edge)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("%w: edge %s %s %s", sdd.ErrNotFound, edge.From, edge.Relation, edge.To)
		}
		return record(ctx, tx, p, from, edge.From, sdd.EvEdgeRemoved, edgeDetail(edge))
	})
}

// insertEdge inserts edge and records edge_added in spec, the From node's spec.
func insertEdge(ctx context.Context, tx *store.Tx, p sdd.Principal, spec sdd.SpecID, edge sdd.Edge) error {
	if err := tx.InsertEdge(ctx, p.TenantID, edge, p.Subject); err != nil {
		return err
	}
	return record(ctx, tx, p, spec, edge.From, sdd.EvEdgeAdded, edgeDetail(edge))
}

func edgeDetail(edge sdd.Edge) map[string]string {
	return map[string]string{"relation": string(edge.Relation), "to": edge.To.String()}
}

// nodeSpec returns the spec a node belongs to (a spec is its own); a missing
// node is sdd.ErrNotFound.
func nodeSpec(ctx context.Context, tx *store.Tx, tenant sdd.TenantID, r sdd.Ref) (sdd.SpecID, error) {
	if r.Type == sdd.NodeSpec {
		s, err := tx.SpecByID(ctx, tenant, sdd.SpecID(r.ID))
		return s.ID, err
	}
	t, err := tx.GetTask(ctx, tenant, sdd.TaskID(r.ID))
	if err != nil {
		return 0, err
	}
	s, err := tx.SpecByName(ctx, tenant, t.Spec)
	return s.ID, err
}
