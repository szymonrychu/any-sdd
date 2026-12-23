package engine

import (
	"context"

	"github.com/szymonrychu/any-sdd/internal/sdd"
	"github.com/szymonrychu/any-sdd/internal/store"
)

// blockers returns the edges touching refs and, per node, its unsatisfied
// depends_on targets.
func blockers(ctx context.Context, tx *store.Tx, tenant sdd.TenantID, refs []sdd.Ref) ([]sdd.Edge, map[sdd.Ref][]sdd.Ref, error) {
	edges, err := tx.EdgesTouching(ctx, tenant, refs)
	if err != nil {
		return nil, nil, err
	}
	var targets []sdd.Ref
	for _, e := range edges {
		if e.Relation == sdd.RelDependsOn {
			targets = append(targets, e.To)
		}
	}
	status, err := tx.Statuses(ctx, tenant, targets)
	if err != nil {
		return nil, nil, err
	}
	return edges, sdd.BlockedBy(edges, status), nil
}

// openByTask returns, per task, the ids of the open decisions scoped to it
// (ds carry State and Locked); a decision of the spec itself blocks no task.
func openByTask(ds []sdd.Decision) map[sdd.Ref][]int64 {
	out := map[sdd.Ref][]int64{}
	for _, d := range ds {
		if d.Task != nil && d.Open() {
			out[*d.Task] = append(out[*d.Task], d.ID)
		}
	}
	return out
}

// markDecisionBlocked sets Blocked on the tasks that an open decision is scoped to.
func markDecisionBlocked(ts []sdd.Task, ds []sdd.Decision) {
	by := openByTask(ds)
	for i, t := range ts {
		ts[i].Blocked = len(by[t.Ref()]) > 0
	}
}

// withBlocked sets Blocked, BlockedBy, BlockedByDecisions, PartOf and DependsOn
// on each task; ds are the decisions of the tasks' specs, and an open one scoped
// to a task blocks it.
func withBlocked(ctx context.Context, tx *store.Tx, tenant sdd.TenantID, ts []sdd.Task, ds []sdd.Decision) ([]sdd.Task, error) {
	byDecision := openByTask(ds)
	refs := make([]sdd.Ref, len(ts))
	for i, t := range ts {
		refs[i] = t.Ref()
	}
	edges, blocked, err := blockers(ctx, tx, tenant, refs)
	for i := range ts {
		r := ts[i].Ref()
		ts[i].BlockedBy = blocked[r]
		ts[i].BlockedByDecisions = byDecision[r]
		ts[i].Blocked = len(blocked[r]) > 0 || len(byDecision[r]) > 0
		ts[i].PartOf, ts[i].DependsOn = nil, nil
		for _, e := range edges {
			switch {
			case e.From != r:
			case e.Relation == sdd.RelPartOf:
				ts[i].PartOf = &e.To
			case e.Relation == sdd.RelDependsOn:
				ts[i].DependsOn = append(ts[i].DependsOn, e.To)
			}
		}
	}
	return ts, err
}

// tree is a spec with its tasks, the edges touching them and what blocks each.
type tree struct {
	spec    sdd.Spec
	tasks   []sdd.Task
	edges   []sdd.Edge
	blocked map[sdd.Ref][]sdd.Ref
}

func loadTree(ctx context.Context, tx *store.Tx, tenant sdd.TenantID, s sdd.Spec) (tr tree, err error) {
	tr.spec = s
	if tr.tasks, err = tx.ListTasks(ctx, tenant, store.TaskQuery{SpecID: s.ID}); err != nil {
		return tr, err
	}
	refs := []sdd.Ref{s.Ref()}
	for _, t := range tr.tasks {
		refs = append(refs, t.Ref())
	}
	if tr.edges, tr.blocked, err = blockers(ctx, tx, tenant, refs); err != nil {
		return tr, err
	}
	ds, err := decisionsOf(ctx, tx, tenant, s)
	markDecisionBlocked(tr.tasks, ds)
	return tr, err
}

// Graph returns the spec, its tasks and the external nodes they depend on,
// with the edges touching the spec's nodes and leaf progress per node.
func (e *Engine) Graph(ctx context.Context, p sdd.Principal, ref string) (g sdd.Graph, err error) {
	err = e.read(ctx, p, sdd.RoleRead, func(tx *store.Tx) error {
		s, err := spec(ctx, tx, p.TenantID, ref)
		if err != nil {
			return err
		}
		tr, err := loadTree(ctx, tx, p.TenantID, s)
		if err != nil {
			return err
		}
		total, per := sdd.Rollup(tr.tasks, tr.edges, tr.blocked)
		g = sdd.Graph{Spec: s.Name, Edges: tr.edges, Nodes: []sdd.Node{{
			Ref: s.Ref(), Title: s.Title, Status: string(s.Status),
			Blocked: len(tr.blocked[s.Ref()]) > 0, Done: total.Done, Total: total.Total,
		}}}
		own := map[sdd.Ref]bool{s.Ref(): true}
		for _, t := range tr.tasks {
			own[t.Ref()] = true
			g.Nodes = append(g.Nodes, sdd.Node{
				Ref: t.Ref(), Title: t.Title, Status: string(t.Status), Kind: t.Kind,
				Blocked: t.Blocked || len(tr.blocked[t.Ref()]) > 0, Done: per[t.ID].Done, Total: per[t.ID].Total,
			})
		}
		var ext []sdd.Ref
		for _, e := range tr.edges {
			for _, r := range []sdd.Ref{e.From, e.To} {
				if !own[r] {
					own[r] = true
					ext = append(ext, r)
				}
			}
		}
		titles, err := tx.Titles(ctx, p.TenantID, ext)
		if err != nil {
			return err
		}
		status, err := tx.Statuses(ctx, p.TenantID, ext)
		if err != nil {
			return err
		}
		for _, r := range ext {
			g.Nodes = append(g.Nodes, sdd.Node{Ref: r, Title: titles[r], Status: status[r], Blocked: len(tr.blocked[r]) > 0, External: true})
		}
		g.Mermaid = sdd.Mermaid(g)
		return nil
	})
	return g, err
}
