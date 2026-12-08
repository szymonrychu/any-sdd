package sdd

import "context"

// Service is the one seam: the CLI, HTTP API and MCP server all call it.
// A spec argument is a spec name or "S-<id>".
type Service interface {
	Whoami(ctx context.Context, p Principal) (Principal, error)
	CreateSpec(ctx context.Context, p Principal, in SpecInput) (Spec, error)
	ListSpecs(ctx context.Context, p Principal, f SpecFilter) ([]Spec, error)
	GetSpec(ctx context.Context, p Principal, spec string) (SpecView, error)
	UpdateSpec(ctx context.Context, p Principal, spec string, patch SpecPatch) (Spec, error)
	PutDoc(ctx context.Context, p Principal, spec string, in DocInput) (Document, error)
	// GetDoc with version 0 returns the latest.
	GetDoc(ctx context.Context, p Principal, spec string, kind DocKind, version int) (Document, error)
	// ListDocs returns newest first.
	ListDocs(ctx context.Context, p Principal, spec string, kind DocKind) ([]DocMeta, error)
	Approve(ctx context.Context, p Principal, spec string, in ApprovalInput) (Approval, error)
	// ListApprovals returns newest first.
	ListApprovals(ctx context.Context, p Principal, spec string) ([]Approval, error)
	CreateTask(ctx context.Context, p Principal, in TaskInput) (Task, error)
	GetTask(ctx context.Context, p Principal, id TaskID) (Task, error)
	UpdateTask(ctx context.Context, p Principal, id TaskID, patch TaskPatch) (Task, error)
	ListTasks(ctx context.Context, p Principal, f TaskFilter) ([]Task, error)
	AddEdge(ctx context.Context, p Principal, e Edge) (Edge, error)
	RemoveEdge(ctx context.Context, p Principal, e Edge) error
	Graph(ctx context.Context, p Principal, spec string) (Graph, error)
	// History returns events in ascending seq.
	History(ctx context.Context, p Principal, f HistoryFilter) ([]Event, error)
}
