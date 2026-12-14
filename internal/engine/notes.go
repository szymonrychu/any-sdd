package engine

import (
	"context"
	"fmt"
	"strconv"

	"github.com/szymonrychu/any-sdd/internal/sdd"
	"github.com/szymonrychu/any-sdd/internal/store"
)

// target resolves a comment or decision target: T-<id> is a task (with its
// spec), anything else a spec name or S-<id> (task 0).
func target(ctx context.Context, tx *store.Tx, tenant sdd.TenantID, ref string) (sdd.Spec, sdd.TaskID, sdd.Ref, error) {
	if r, err := sdd.ParseRef(ref); err == nil && r.Type == sdd.NodeTask {
		t, err := tx.GetTask(ctx, tenant, sdd.TaskID(r.ID))
		if err != nil {
			return sdd.Spec{}, 0, r, err
		}
		s, err := tx.SpecByName(ctx, tenant, t.Spec)
		return s, t.ID, r, err
	}
	s, err := spec(ctx, tx, tenant, ref)
	return s, 0, s.Ref(), err
}

// AddComment appends a comment to a spec or task of a non-archived spec.
func (e *Engine) AddComment(ctx context.Context, p sdd.Principal, ref, body string) (c sdd.Comment, err error) {
	if err = e.allow(p, sdd.RoleWrite); err != nil {
		return c, err
	}
	if err = sdd.ValidComment(body); err != nil {
		return c, err
	}
	err = e.write(ctx, p, sdd.RoleWrite, func(tx *store.Tx) error {
		s, task, entity, err := target(ctx, tx, p.TenantID, ref)
		if err != nil {
			return err
		}
		if err := writable(s); err != nil {
			return err
		}
		if c, err = tx.InsertComment(ctx, p.TenantID, s.ID, task, body, p.Subject); err != nil {
			return err
		}
		return record(ctx, tx, p, s.ID, entity, sdd.EvComment, map[string]string{"comment": strconv.FormatInt(c.ID, 10)})
	})
	return c, err
}

// ListComments returns the comments on a spec or task, oldest first.
func (e *Engine) ListComments(ctx context.Context, p sdd.Principal, ref string) (out []sdd.Comment, err error) {
	err = e.read(ctx, p, sdd.RoleRead, func(tx *store.Tx) error {
		s, task, _, err := target(ctx, tx, p.TenantID, ref)
		if err != nil {
			return err
		}
		out, err = tx.ListComments(ctx, p.TenantID, s.ID, task)
		return err
	})
	return out, err
}

// AddDecision records a decision, open or (for an import) already chosen.
func (e *Engine) AddDecision(ctx context.Context, p sdd.Principal, ref string, in sdd.DecisionInput) (d sdd.Decision, err error) {
	if err = e.allow(p, sdd.RoleWrite); err != nil {
		return d, err
	}
	if err = in.Validate(); err != nil {
		return d, err
	}
	err = e.write(ctx, p, sdd.RoleWrite, func(tx *store.Tx) error {
		s, task, entity, err := target(ctx, tx, p.TenantID, ref)
		if err != nil {
			return err
		}
		if err := writable(s); err != nil {
			return err
		}
		var card sdd.Card
		if in.Card != 0 {
			if card, err = markableCard(ctx, tx, p.TenantID, s, in.Card); err != nil {
				return err
			}
		}
		if d, err = tx.InsertDecision(ctx, p.TenantID, s.ID, task, in, p.Subject); err != nil {
			return err
		}
		if in.Card != 0 {
			if err := placeMarker(ctx, tx, p, s, card, d.ID); err != nil {
				return err
			}
		}
		return record(ctx, tx, p, s.ID, entity, sdd.EvDecision, decisionDetail(d, "added"))
	})
	return d, err
}

// Decide chooses an option of an existing decision; choosing again changes it.
func (e *Engine) Decide(ctx context.Context, p sdd.Principal, id int64, chosen int, note string) (d sdd.Decision, err error) {
	err = e.write(ctx, p, sdd.RoleWrite, func(tx *store.Tx) error {
		if d, err = tx.GetDecision(ctx, p.TenantID, id); err != nil {
			return err
		}
		in := sdd.DecisionInput{Question: d.Question, Options: d.Options, Recommended: d.Recommended, Chosen: chosen, Note: note}
		if err := in.Validate(); err != nil {
			return err
		}
		if chosen < 0 {
			return fmt.Errorf("%w: chosen must be an option index 0 to %d", sdd.ErrInvalid, len(d.Options)-1)
		}
		s, err := tx.SpecByName(ctx, p.TenantID, d.Spec)
		if err != nil {
			return err
		}
		if err := writable(s); err != nil {
			return err
		}
		if err := tx.SetDecision(ctx, p.TenantID, id, chosen, note, p.Subject); err != nil {
			return err
		}
		if d, err = tx.GetDecision(ctx, p.TenantID, id); err != nil {
			return err
		}
		entity := s.Ref()
		if d.Task != nil {
			entity = *d.Task
		}
		return record(ctx, tx, p, s.ID, entity, sdd.EvDecision, decisionDetail(d, "decided"))
	})
	return d, err
}

func decisionDetail(d sdd.Decision, op string) map[string]string {
	m := map[string]string{"decision": strconv.FormatInt(d.ID, 10), "op": op}
	if !d.Open() {
		m["chosen"] = d.Options[d.Chosen]
	}
	return m
}

// ListDecisions returns a spec's decisions (its tasks' too), filtered by Open.
func (e *Engine) ListDecisions(ctx context.Context, p sdd.Principal, f sdd.DecisionFilter) (out []sdd.Decision, err error) {
	err = e.read(ctx, p, sdd.RoleRead, func(tx *store.Tx) error {
		s, err := spec(ctx, tx, p.TenantID, f.Spec)
		if err != nil {
			return err
		}
		out, err = tx.ListDecisions(ctx, p.TenantID, s.ID)
		return err
	})
	if err != nil || f.Open == nil {
		return out, err
	}
	kept := out[:0]
	for _, d := range out {
		if d.Open() == *f.Open {
			kept = append(kept, d)
		}
	}
	return kept, nil
}

// markableCard locks the spec as every card write does and returns card id,
// which must belong to s (else sdd.ErrNotFound).
func markableCard(ctx context.Context, tx *store.Tx, t sdd.TenantID, s sdd.Spec, id int) (sdd.Card, error) {
	if err := tx.LockSpec(ctx, t, s.ID); err != nil {
		return sdd.Card{}, err
	}
	c, err := tx.GetCard(ctx, t, id)
	if err == nil && c.Spec != s.Name {
		err = sdd.NotFound("card %d in spec %s", id, s.Name)
	}
	return c, err
}

// placeMarker appends the marker of decision id to the body of card c.
func placeMarker(ctx context.Context, tx *store.Tx, p sdd.Principal, s sdd.Spec, c sdd.Card, id int64) error {
	body := sdd.DecisionMarker(id)
	if c.Body != "" {
		body = c.Body + "\n\n" + body
	}
	patch := sdd.CardPatch{Body: &body}
	if err := patch.Validate(); err != nil {
		return err
	}
	if err := tx.UpdateCardFields(ctx, p.TenantID, c.ID, patch); err != nil {
		return err
	}
	c.Body = body
	return cardEvent(ctx, tx, p, s, "update", c)
}
