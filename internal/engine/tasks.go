package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/damnedmaker/any-sdd/internal/sdd"
	"github.com/damnedmaker/any-sdd/internal/store"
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
		s, err := writableSpec(ctx, tx, p.TenantID, in.Spec)
		if err != nil {
			return err
		}
		t, err = newTask(ctx, tx, p, &s, in)
		return err
	})
	if err == nil {
		t.URL = e.pageURL(p.TenantID, t.Ref())
	}
	return t, err
}

// newTask is createTask for a caller's own task: a build task sends an approved
// spec back to review, and one that is created already under way (an import)
// must be allowed to start.
func newTask(ctx context.Context, tx *store.Tx, p sdd.Principal, s *sdd.Spec, in sdd.TaskInput) (sdd.Task, error) {
	t, created, err := createTask(ctx, tx, p, *s, in)
	if err != nil || !created {
		return t, err
	}
	before := s.Status
	if t.Builds() {
		if err := sendBack(ctx, tx, p, s); err != nil {
			return t, err
		}
	}
	if t.Status == sdd.TaskInProgress || t.Status == sdd.TaskReview {
		err = startNow(p, *s, before, t)
	}
	return t, err
}

// createTask inserts one task of s, with its part_of edge when in.PartOf is
// set and its imported initial status. A task already holding in.ExternalRef
// is returned as it is (created false); in another spec it is a conflict.
func createTask(ctx context.Context, tx *store.Tx, p sdd.Principal, s sdd.Spec, in sdd.TaskInput) (sdd.Task, bool, error) {
	if in.ExternalRef != "" {
		old, err := tx.TaskByExternalRef(ctx, p.TenantID, in.ExternalRef)
		switch {
		case err == nil && old.Spec != s.Name:
			return old, false, fmt.Errorf("%w: external_ref %s is task %s of spec %s", sdd.ErrConflict, in.ExternalRef, old.Ref(), old.Spec)
		case err == nil:
			return old, false, nil
		case !errors.Is(err, sdd.ErrNotFound):
			return old, false, err
		}
	}
	parent := sdd.Ref{Type: sdd.NodeTask, ID: int64(in.PartOf)}
	if in.PartOf != 0 {
		pt, err := tx.GetTask(ctx, p.TenantID, in.PartOf)
		if errors.Is(err, sdd.ErrNotFound) || err == nil && pt.Spec != s.Name {
			return sdd.Task{}, false, fmt.Errorf("%w: part_of %s must be a task of spec %s", sdd.ErrInvalid, parent, s.Name)
		}
		if err != nil {
			return sdd.Task{}, false, err
		}
	}
	t, err := tx.InsertTask(ctx, p.TenantID, s.ID, in, p.Subject)
	if err != nil {
		return t, false, err
	}
	if err := record(ctx, tx, p, s.ID, t.Ref(), sdd.EvTaskCreated, nil); err != nil {
		return t, false, err
	}
	if in.Status != "" && in.Status != sdd.TaskTodo {
		if _, err := tx.SetTaskStatus(ctx, p.TenantID, t.ID, sdd.TaskTodo, in.Status); err != nil {
			return t, false, err
		}
		if err := record(ctx, tx, p, s.ID, t.Ref(), sdd.EvTaskStatus, map[string]string{"from": string(sdd.TaskTodo), "to": string(in.Status), "imported": "true"}); err != nil {
			return t, false, err
		}
		t.Status = in.Status
	}
	if in.PartOf == 0 {
		return t, true, nil
	}
	return t, true, insertEdge(ctx, tx, p, s.ID, sdd.Edge{From: t.Ref(), Relation: sdd.RelPartOf, To: parent})
}

// CreateTaskTree adds nested tasks under partOf (0 for top level) in one
// transaction: all or nothing. Children get part_of their parent; depends_on
// names a key of this call or an existing T-<id> / S-<id>. It returns the new
// tasks depth first.
func (e *Engine) CreateTaskTree(ctx context.Context, p sdd.Principal, ref string, partOf sdd.TaskID, nodes []sdd.TaskNode) (out []sdd.Task, err error) {
	if err = e.allow(p, sdd.RoleWrite); err != nil {
		return nil, err
	}
	if err = sdd.ValidateTaskTree(nodes); err != nil {
		return nil, err
	}
	err = e.write(ctx, p, sdd.RoleWrite, func(tx *store.Tx) error {
		s, err := writableSpec(ctx, tx, p.TenantID, ref)
		if err != nil {
			return err
		}
		keys := map[string]sdd.Ref{}
		type dep struct {
			from sdd.Ref
			to   string
		}
		var deps []dep
		var insert func(parent sdd.TaskID, nodes []sdd.TaskNode) error
		insert = func(parent sdd.TaskID, nodes []sdd.TaskNode) error {
			for _, n := range nodes {
				t, err := newTask(ctx, tx, p, &s, sdd.TaskInput{Spec: s.Name, Title: n.Title, Body: n.Body, Kind: n.Kind, Assignee: n.Assignee, PartOf: parent,
					Labels: n.Labels, ExternalRef: n.ExternalRef, Status: n.Status})
				if err != nil {
					return err
				}
				out = append(out, t)
				if n.Key != "" {
					keys[n.Key] = t.Ref()
				}
				for _, d := range n.DependsOn {
					deps = append(deps, dep{t.Ref(), d})
				}
				if err := insert(t.ID, n.Children); err != nil {
					return err
				}
			}
			return nil
		}
		if err := insert(partOf, nodes); err != nil {
			return err
		}
		for _, d := range deps {
			to, ok := keys[d.to]
			if !ok {
				if to, err = sdd.ParseRef(d.to); err != nil {
					return fmt.Errorf("%w: depends_on %q is neither a key of this call nor S-<id> / T-<id>", sdd.ErrInvalid, d.to)
				}
				if _, err := nodeSpec(ctx, tx, p.TenantID, to); err != nil {
					return err
				}
			}
			// A re-run import finds the edges of its existing tasks in place.
			if err := insertEdge(ctx, tx, p, s.ID, sdd.Edge{From: d.from, Relation: sdd.RelDependsOn, To: to}); err != nil && !errors.Is(err, sdd.ErrExists) {
				return err
			}
		}
		out, err = withBlocked(ctx, tx, p.TenantID, out, nil) // new tasks have no decisions
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// GetTask returns the task with Blocked derived.
func (e *Engine) GetTask(ctx context.Context, p sdd.Principal, id sdd.TaskID) (t sdd.Task, err error) {
	err = e.read(ctx, p, sdd.RoleRead, func(tx *store.Tx) error {
		t, err = getTask(ctx, tx, p.TenantID, id)
		return err
	})
	if err == nil {
		t.URL = e.pageURL(p.TenantID, t.Ref())
	}
	return t, err
}

// getTask returns the task with Blocked derived.
func getTask(ctx context.Context, tx *store.Tx, tenant sdd.TenantID, id sdd.TaskID) (sdd.Task, error) {
	t, err := tx.GetTask(ctx, tenant, id)
	if err != nil {
		return t, err
	}
	s, err := tx.SpecByName(ctx, tenant, t.Spec)
	if err != nil {
		return t, err
	}
	ds, err := decisionsOf(ctx, tx, tenant, s)
	if err != nil {
		return t, err
	}
	ts, err := withBlocked(ctx, tx, tenant, []sdd.Task{t}, ds)
	return ts[0], err
}

// UpdateTask sets title, body, assignee and evidence, then moves the status through a
// guarded transition; an archived spec is sdd.ErrConflict. Title and body are
// fixed once work on the task has started. A task of an unapproved spec starts
// only as sdd.TaskStartAllowed says. The first task started moves an approved
// spec to in_progress. New text of a build task, dropping or restoring one and
// making a research task one send an approved spec back to review. Evidence is
// as sdd.TaskPatch says.
func (e *Engine) UpdateTask(ctx context.Context, p sdd.Principal, id sdd.TaskID, patch sdd.TaskPatch) (t sdd.Task, err error) {
	err = e.write(ctx, p, sdd.RoleWrite, func(tx *store.Tx) error {
		if patch.Status != nil || patch.Labels != nil || patch.Title != nil || patch.Body != nil || patch.Evidence != nil {
			// a start may start the spec (see checkStart), and a dropped label,
			// a text change or a dropped task must not slip past a start, nor a
			// removed evidence past a close: all before the status is read
			if err := tx.LockSpecRanks(ctx, p.TenantID); err != nil {
				return err
			}
		}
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
		if err := lockedText(ctx, tx, p.TenantID, t, &patch); err != nil {
			return err
		}
		edited, counts := buildChange(t, patch)
		if counts { // under the spec lock, so an approval cannot slip in between
			if err := tx.LockSpec(ctx, p.TenantID, s.ID); err != nil {
				return err
			}
			if s, err = lockedSpec(ctx, tx, p.TenantID, s); err != nil {
				return err
			}
		}
		before := s.Status
		// evidence given with a status is told by the status event
		if patch.Title != nil || patch.Body != nil || patch.Assignee != nil || patch.Labels != nil || patch.Evidence != nil && patch.Status == nil {
			in := sdd.TaskInput{Title: t.Title, Body: t.Body}
			if patch.Labels != nil {
				in.Labels = *patch.Labels
				if slices.Contains(in.Labels, sdd.LabelResearch) && !slices.Contains(t.Labels, sdd.LabelResearch) {
					return fmt.Errorf("%w: label %s is set when a task is created and cannot be added to %s", sdd.ErrConflict, sdd.LabelResearch, t.Ref())
				}
				if slices.Contains(t.Labels, sdd.LabelResearch) && !slices.Contains(in.Labels, sdd.LabelResearch) {
					if err := researchRemovable(ctx, tx, p.TenantID, t); err != nil {
						return err
					}
				}
				t.Labels = in.Labels // a start in the same call is judged by the new labels
			}
			if patch.Title != nil {
				in.Title = *patch.Title
			}
			if patch.Body != nil {
				in.Body = *patch.Body
			}
			if err := in.Validate(); err != nil {
				return err
			}
			if err := tx.UpdateTaskFields(ctx, p.TenantID, id, patch.Title, patch.Body, patch.Assignee, patch.Labels); err != nil {
				return err
			}
			var detail map[string]string
			if edited {
				detail = map[string]string{sdd.DetailChanged: "true"}
			}
			if err := record(ctx, tx, p, s.ID, t.Ref(), sdd.EvTaskUpdated, detail); err != nil {
				return err
			}
		}
		if counts {
			if err := sendBack(ctx, tx, p, &s); err != nil {
				return err
			}
		}
		evidence := t.Evidence
		switch {
		case patch.Evidence != nil:
			evidence = strings.TrimSpace(*patch.Evidence)
			if err := sdd.ValidEvidence(evidence); err != nil {
				return err
			}
			if evidence == "" && t.Evidence != "" && patch.Status == nil && t.Status == sdd.TaskDone && p.Agent != "" {
				return fmt.Errorf("%w: %s is done, an agent cannot remove its evidence", sdd.ErrInvalid, t.Ref())
			}
		case patch.Status != nil && (*patch.Status == sdd.TaskTodo || *patch.Status == sdd.TaskInProgress):
			evidence = "" // work goes on: the next close needs new evidence
		}
		if evidence != t.Evidence {
			if err := tx.SetTaskEvidence(ctx, p.TenantID, id, evidence); err != nil {
				return err
			}
			t.Evidence = evidence
		}
		if patch.Status != nil {
			if *patch.Status == sdd.TaskInProgress && s.Status != before {
				if err := startNow(p, s, before, t); err != nil {
					return err
				}
			}
			if err := setTaskStatus(ctx, tx, p, s, t, *patch.Status); err != nil {
				return err
			}
		}
		t, err = getTask(ctx, tx, p.TenantID, id)
		return err
	})
	if err != nil {
		return t, err
	}
	t.URL = e.pageURL(p.TenantID, t.Ref())
	if patch.Status != nil && *patch.Status == sdd.TaskInProgress {
		// after the commit, outside the rank lock; only a warning, so a failed
		// read must not turn a done start into an error
		if t.FinishFirst, err = e.finishFirst(ctx, p, t.Spec); err != nil {
			e.log.WarnContext(ctx, "list unfinished specs", "task", t.Ref().String(), "error", err)
		}
	}
	return t, nil
}

// researchRemovable refuses to drop the research label once t has left todo or
// was ever started: it would hide from the approver that work began before the
// approval.
func researchRemovable(ctx context.Context, tx *store.Tx, tenant sdd.TenantID, t sdd.Task) error {
	evs, err := tx.Events(ctx, tenant, store.EventQuery{Task: t.ID, Kind: sdd.EvTaskStatus})
	if err != nil {
		return err
	}
	if t.Status != sdd.TaskTodo || sdd.WorkStarted(t.Status, evs) {
		return fmt.Errorf("%w: label %s cannot be removed from %s: it has left todo or was started before", sdd.ErrConflict, sdd.LabelResearch, t.Ref())
	}
	return nil
}

// lockedText refuses a new title or body once work on t has started, that is
// once it was ever in_progress, review or done, so moving it back does not
// unlock it. A text sent unchanged is dropped from the patch: forms send all
// fields, with CRLF line ends.
func lockedText(ctx context.Context, tx *store.Tx, tenant sdd.TenantID, t sdd.Task, patch *sdd.TaskPatch) error {
	if patch.Title == nil && patch.Body == nil {
		return nil
	}
	evs, err := tx.Events(ctx, tenant, store.EventQuery{Task: t.ID, Kind: sdd.EvTaskStatus})
	if err != nil {
		return err
	}
	if !sdd.WorkStarted(t.Status, evs) {
		return nil
	}
	if textDiffers(t, *patch) {
		return fmt.Errorf("%w: work on %s has started, its title and body are locked; add a comment instead", sdd.ErrConflict, t.Ref())
	}
	patch.Title, patch.Body = nil, nil
	return nil
}

// textDiffers reports whether patch gives t another title or body.
func textDiffers(t sdd.Task, patch sdd.TaskPatch) bool {
	lf := func(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }
	return patch.Title != nil && *patch.Title != t.Title || patch.Body != nil && lf(*patch.Body) != lf(t.Body)
}

// setTaskStatus moves t to to with task_status; starting a task of an approved
// spec also moves the spec to in_progress, where a lost race is not an error
// and an open decision scoped to t or an unfinished dependency of the spec
// refuses the start. A task in review goes back to in_progress also while a
// spec approved before waits for its next approval: running tasks may finish.
// An agent closes a task only with evidence; a person needs none.
func setTaskStatus(ctx context.Context, tx *store.Tx, p sdd.Principal, s sdd.Spec, t sdd.Task, to sdd.TaskStatus) error {
	if err := sdd.TaskTransition(t.Status, to); err != nil {
		return err
	}
	if to == sdd.TaskDone && p.Agent != "" && t.Evidence == "" {
		return fmt.Errorf("%w: %s cannot move to done without evidence: pass evidence in the same update, a test run, commit or log line", sdd.ErrInvalid, t.Ref())
	}
	if to == sdd.TaskInProgress {
		if err := sdd.TaskStartAllowed(p, s, t); err != nil {
			as, aerr := tx.ListApprovals(ctx, p.TenantID, s.ID)
			if aerr != nil {
				return aerr
			}
			if t.Status != sdd.TaskReview || lastApproval(as) == nil {
				return err
			}
		}
		if err := unasked(ctx, tx, p.TenantID, s, t); err != nil {
			return err
		}
	}
	var err error
	move := func() error {
		ok, err := tx.SetTaskStatus(ctx, p.TenantID, t.ID, t.Status, to)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("%w: task %s is no longer %s", sdd.ErrConflict, t.Ref(), t.Status)
		}
		return record(ctx, tx, p, s.ID, t.Ref(), sdd.EvTaskStatus, map[string]string{"from": string(t.Status), "to": string(to)})
	}
	if sdd.Satisfied(sdd.NodeTask, string(to)) {
		err = satisfying(ctx, tx, p, t.Ref(), s.ID, move)
	} else {
		err = move()
	}
	if err != nil {
		return err
	}
	if to == sdd.TaskInProgress && p.Agent != "" {
		level := sdd.LevelWork
		if u, err := tx.SubscriptionOf(ctx, p.TenantID, s.ID, p.Agent); err == nil {
			level = u.Level
		} else if !errors.Is(err, sdd.ErrNotFound) {
			return err
		}
		if _, err := upsertSubscription(ctx, tx, p, s, p.Agent, p.Session, "", level); err != nil {
			return err
		}
	}
	if to != sdd.TaskInProgress || s.Status != sdd.SpecApproved {
		return nil
	}
	if err := checkStart(ctx, tx, p.TenantID, s, sdd.SpecInProgress); err != nil {
		return err
	}
	if ok, err := tx.SetSpecStatus(ctx, p.TenantID, s.ID, sdd.SpecApproved, sdd.SpecInProgress); err != nil || !ok {
		return err
	}
	return event(ctx, tx, p, s, sdd.EvSpecStatus, map[string]string{"from": string(sdd.SpecApproved), "to": string(sdd.SpecInProgress)})
}

// unasked refuses to start t while an open decision is scoped to it. It locks
// the spec, as asking does, so a question cannot slip in before the start.
func unasked(ctx context.Context, tx *store.Tx, tenant sdd.TenantID, s sdd.Spec, t sdd.Task) error {
	if err := tx.LockSpec(ctx, tenant, s.ID); err != nil {
		return err
	}
	ds, err := decisionsOf(ctx, tx, tenant, s)
	if err != nil {
		return err
	}
	ids := openByTask(ds)[t.Ref()]
	if len(ids) == 0 {
		return nil
	}
	q, err := pick(ds, ids[0])
	if err != nil {
		return err
	}
	return fmt.Errorf("%w: task %s cannot start: decision %d is open: %q; it waits for an answer", sdd.ErrConflict, t.Ref(), q.ID, q.Question)
}

// ListTasks lists the tenant's tasks matching f, Blocked derived and filtered last.
func (e *Engine) ListTasks(ctx context.Context, p sdd.Principal, f sdd.TaskFilter) (out []sdd.Task, err error) {
	err = e.read(ctx, p, sdd.RoleRead, func(tx *store.Tx) error {
		q := store.TaskQuery{Status: f.Status, Assignee: f.Assignee, Label: f.Label}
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
		ds, err := decisionsOfTasks(ctx, tx, p.TenantID, out)
		if err != nil {
			return err
		}
		out, err = withBlocked(ctx, tx, p.TenantID, out, ds)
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

// decisionsOfTasks returns the decisions of the specs the tasks belong to,
// loaded once per spec, so a short task list reads only the decisions it needs.
func decisionsOfTasks(ctx context.Context, tx *store.Tx, t sdd.TenantID, tasks []sdd.Task) ([]sdd.Decision, error) {
	var out []sdd.Decision
	seen := map[string]bool{}
	for _, k := range tasks {
		if seen[k.Spec] {
			continue
		}
		seen[k.Spec] = true
		s, err := tx.SpecByName(ctx, t, k.Spec)
		if err != nil {
			return nil, err
		}
		ds, err := decisionsOf(ctx, tx, t, s)
		if err != nil {
			return nil, err
		}
		out = append(out, ds...)
	}
	return out, nil
}
