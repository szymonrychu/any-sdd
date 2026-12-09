package engine

import (
	"context"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// Task, edge, graph and history methods arrive with the task store (S-296 step 10).

// CreateTask is not implemented yet.
func (e *Engine) CreateTask(context.Context, sdd.Principal, sdd.TaskInput) (sdd.Task, error) {
	return sdd.Task{}, sdd.ErrNotImplemented
}

// GetTask is not implemented yet.
func (e *Engine) GetTask(context.Context, sdd.Principal, sdd.TaskID) (sdd.Task, error) {
	return sdd.Task{}, sdd.ErrNotImplemented
}

// UpdateTask is not implemented yet.
func (e *Engine) UpdateTask(context.Context, sdd.Principal, sdd.TaskID, sdd.TaskPatch) (sdd.Task, error) {
	return sdd.Task{}, sdd.ErrNotImplemented
}

// ListTasks is not implemented yet.
func (e *Engine) ListTasks(context.Context, sdd.Principal, sdd.TaskFilter) ([]sdd.Task, error) {
	return nil, sdd.ErrNotImplemented
}

// AddEdge is not implemented yet.
func (e *Engine) AddEdge(context.Context, sdd.Principal, sdd.Edge) (sdd.Edge, error) {
	return sdd.Edge{}, sdd.ErrNotImplemented
}

// RemoveEdge is not implemented yet.
func (e *Engine) RemoveEdge(context.Context, sdd.Principal, sdd.Edge) error {
	return sdd.ErrNotImplemented
}

// Graph is not implemented yet.
func (e *Engine) Graph(context.Context, sdd.Principal, string) (sdd.Graph, error) {
	return sdd.Graph{}, sdd.ErrNotImplemented
}

// History is not implemented yet.
func (e *Engine) History(context.Context, sdd.Principal, sdd.HistoryFilter) ([]sdd.Event, error) {
	return nil, sdd.ErrNotImplemented
}
