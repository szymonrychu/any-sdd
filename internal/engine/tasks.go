package engine

import (
	"context"
	"errors"
	"fmt"

	"github.com/szymonrychu/any-sdd/internal/sdd"
	"github.com/szymonrychu/any-sdd/internal/store"
)

// CreateTask adds a todo task to a non-archived spec; PartOf links it to a
// parent task of the same spec in the same transaction.
func (e *Engine) CreateTask(ctx context.Context, p sdd.Principal, in sdd.TaskInput) (t sdd.Task, err error) {
	if err = e.allow(p, sdd.RoleWrite); err != nil {
		return t, err
	}
	if err = in.Validate(); err != nil {
		return t, err
	}
	err = e.write(ctx, p, sdd.RoleWrite, func(tx *store.Tx) error {
		s, err := spec(ctx, tx, p.TenantID, in.Spec)
		if err != nil {
			return err
		}
		if err := writable(s); err != nil {
			return err
		}
		parent := sdd.Ref{Type: sdd.NodeTask, ID: int64(in.PartOf)}
		if in.PartOf != 0 {
			pt, err := tx.GetTask(ctx, p.TenantID, in.PartOf)
			if errors.Is(err, sdd.ErrNotFound) || err == nil && pt.Spec != s.Name {
				return fmt.Errorf("%w: part_of %s must be a task of spec %s", sdd.ErrInvalid, parent, s.Name)
			}
			if err != nil {
				return err
			}
		}
		if t, err = tx.InsertTask(ctx, p.TenantID, s.ID, in, p.Subject); err != nil {
			return err
		}
		if err := record(ctx, tx, p, s.ID, t.Ref(), sdd.EvTaskCreated, nil); err != nil {
			return err
		}
		if in.PartOf == 0 {
			return nil
		}
		return insertEdge(ctx, tx, p, s.ID, sdd.Edge{From: t.Ref(), Relation: sdd.RelPartOf, To: parent})
	})
	return t, err
}

// GetTask returns the task with Blocked derived.
func (e *Engine) GetTask(ctx context.Context, p sdd.Principal, id sdd.TaskID) (t sdd.Task, err error) {
	err = e.read(ctx, p, sdd.RoleRead, func(tx *store.Tx) error {
		t, err = getTask(ctx, tx, p.TenantID, id)
		return err
	})
	return t, err
}

// getTask returns the task with Blocked derived.
func getTask(ctx context.Context, tx *store.Tx, tenant sdd.TenantID, id sdd.TaskID) (sdd.Task, error) {
	t, err := tx.GetTask(ctx, tenant, id)
	if err != nil {
		return t, err
	}
	ts, err := withBlocked(ctx, tx, tenant, []sdd.Task{t})
	return ts[0], err
}

// UpdateTask sets title, body and assignee, then moves the status through a
// guarded transition; an archived spec is sdd.ErrConflict. The first task started moves an approved spec to in_progress.
func (e *Engine) UpdateTask(ctx context.Context, p sdd.Principal, id sdd.TaskID, patch sdd.TaskPatch) (t sdd.Task, err error) {
	err = e.write(ctx, p, sdd.RoleWrite, func(tx *store.Tx) error {
		if t, err = tx.GetTask(ctx, p.TenantID, id); err != nil {
			return err
		}
		s, err := tx.SpecByName(ctx, p.TenantID, t.Spec)
		if err != nil {
			return err
		}
		if err := writable(s); err != nil {
			return err
		}
		if patch.Title != nil || patch.Body != nil || patch.Assignee != nil {
			in := sdd.TaskInput{Title: t.Title, Body: t.Body}
			if patch.Title != nil {
				in.Title = *patch.Title
			}
			if patch.Body != nil {
				in.Body = *patch.Body
			}
			if err := in.Validate(); err != nil {
				return err
			}
			if err := tx.UpdateTaskFields(ctx, p.TenantID, id, patch.Title, patch.Body, patch.Assignee); err != nil {
				return err
			}
			if err := record(ctx, tx, p, s.ID, t.Ref(), sdd.EvTaskUpdated, nil); err != nil {
				return err
			}
		}
		if patch.Status != nil {
			if err := setTaskStatus(ctx, tx, p, s, t, *patch.Status); err != nil {
				return err
			}
		}
		t, err = getTask(ctx, tx, p.TenantID, id)
		return err
	})
	return t, err
}

// setTaskStatus moves t to to with task_status; starting a task of an approved
// spec also moves the spec to in_progress, where a lost race is not an error.
func setTaskStatus(ctx context.Context, tx *store.Tx, p sdd.Principal, s sdd.Spec, t sdd.Task, to sdd.TaskStatus) error {
	if err := sdd.TaskTransition(t.Status, to); err != nil {
		return err
	}
	ok, err := tx.SetTaskStatus(ctx, p.TenantID, t.ID, t.Status, to)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: task %s is no longer %s", sdd.ErrConflict, t.Ref(), t.Status)
	}
	if err := record(ctx, tx, p, s.ID, t.Ref(), sdd.EvTaskStatus, map[string]string{"from": string(t.Status), "to": string(to)}); err != nil {
		return err
	}
	if to != sdd.TaskInProgress || s.Status != sdd.SpecApproved {
		return nil
	}
	if ok, err = tx.SetSpecStatus(ctx, p.TenantID, s.ID, sdd.SpecApproved, sdd.SpecInProgress); err != nil || !ok {
		return err
	}
	return event(ctx, tx, p, s, sdd.EvSpecStatus, map[string]string{"from": string(sdd.SpecApproved), "to": string(sdd.SpecInProgress)})
}

// ListTasks lists the tenant's tasks matching f, Blocked derived and filtered last.
func (e *Engine) ListTasks(ctx context.Context, p sdd.Principal, f sdd.TaskFilter) (out []sdd.Task, err error) {
	err = e.read(ctx, p, sdd.RoleRead, func(tx *store.Tx) error {
		q := store.TaskQuery{Status: f.Status, Assignee: f.Assignee}
		if f.Spec != "" {
			s, err := spec(ctx, tx, p.TenantID, f.Spec)
			if err != nil {
				return err
			}
			q.SpecID = s.ID
		}
		if out, err = tx.ListTasks(ctx, p.TenantID, q); err != nil {
			return err
		}
		out, err = withBlocked(ctx, tx, p.TenantID, out)
		return err
	})
	if err != nil || f.Blocked == nil {
		return out, err
	}
	kept := out[:0]
	for _, t := range out {
		if t.Blocked == *f.Blocked {
			kept = append(kept, t)
		}
	}
	return kept, nil
}
