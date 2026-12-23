package engine

import (
	"context"
	"fmt"
	"slices"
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
		// before reading the decision it replaces or follows, so the ready
		// count is serialized and a new open decision cannot slip past the
		// approval gate; see Decide
		if err := tx.LockSpec(ctx, p.TenantID, s.ID); err != nil {
			return err
		}
		if s, err = lockedSpec(ctx, tx, p.TenantID, s); err != nil {
			return err
		}
		before, err := decisionsOf(ctx, tx, p.TenantID, s)
		if err != nil {
			return err
		}
		var card sdd.Card
		if in.Card != 0 {
			if card, err = markableCard(ctx, tx, p.TenantID, s, in.Card); err != nil {
				return err
			}
		}
		var old sdd.Decision
		if in.Replaces != 0 {
			if old, err = tx.GetDecision(ctx, p.TenantID, in.Replaces); err != nil {
				return err
			}
			if err = replaceable(old, s); err != nil {
				return err
			}
			if err = frozen(s, old, sdd.DecideInput{Withdraw: true}); err != nil {
				return err
			}
		}
		var link store.DecisionLink
		if in.Parent != 0 {
			if link, err = parentLink(ctx, tx, p.TenantID, s, in); err != nil {
				return err
			}
		}
		if d, err = tx.InsertDecisionUnder(ctx, p.TenantID, s.ID, task, in, link, p.Subject); err != nil {
			return err
		}
		if in.Card != 0 {
			if err := placeMarker(ctx, tx, p, s, card, d.ID); err != nil {
				return err
			}
		}
		if err := record(ctx, tx, p, s.ID, entity, sdd.EvDecision, decisionDetail(d, "added")); err != nil {
			return err
		}
		if in.Replaces != 0 {
			if err := tx.RetireDecision(ctx, p.TenantID, old.ID, d.ID, ""); err != nil {
				return err
			}
			old.ReplacedBy = d.ID
			if err := record(ctx, tx, p, s.ID, decisionEntity(s, old), sdd.EvDecision, decisionDetail(old, "replaced")); err != nil {
				return err
			}
		}
		after, err := decisionsOf(ctx, tx, p.TenantID, s)
		if err != nil {
			return err
		}
		if d, err = pick(after, d.ID); err != nil {
			return err
		}
		return recordReady(ctx, tx, p, s, d.ID, openDecisions(before), after)
	})
	return d, err
}

// parentLink checks that in.Parent is a live decision of spec s with an option
// in.ParentOption (an option id) and that the new decision does not replace it.
// A parent is set only at creation, so the tree has no loops and no depth cap.
func parentLink(ctx context.Context, tx *store.Tx, t sdd.TenantID, s sdd.Spec, in sdd.DecisionInput) (store.DecisionLink, error) {
	parent, err := tx.GetDecision(ctx, t, in.Parent)
	if err != nil {
		return store.DecisionLink{}, err
	}
	if err := replaceable(parent, s); err != nil {
		return store.DecisionLink{}, err
	}
	if parent.OptionIndex(in.ParentOption) < 0 {
		return store.DecisionLink{}, fmt.Errorf("%w: decision %d has no option id %d (option_ids %v)", sdd.ErrInvalid, parent.ID, in.ParentOption, parent.OptionIDs)
	}
	if in.Replaces == 0 && in.Chosen < 0 {
		return store.DecisionLink{Parent: parent.ID, ParentOption: in.ParentOption}, nil
	}
	ds, err := decisionsOf(ctx, tx, t, s)
	if err != nil {
		return store.DecisionLink{}, err
	}
	if in.Replaces != 0 && inBranch(ds, in.Replaces, parent.ID) {
		return store.DecisionLink{}, fmt.Errorf("%w: a decision cannot be a follow-up inside the branch of the one it replaces", sdd.ErrInvalid)
	}
	if in.Chosen >= 0 { // an import would be answered inside a locked branch
		if p, err := pick(ds, parent.ID); err != nil || p.Locked || p.ChosenID() != in.ParentOption {
			return store.DecisionLink{}, fmt.Errorf("%w: a follow-up of decision %d option %d is locked until that option is chosen, so it cannot be imported as decided", sdd.ErrConflict, parent.ID, in.ParentOption)
		}
	}
	return store.DecisionLink{Parent: parent.ID, ParentOption: in.ParentOption}, nil
}

// decisionsOf returns the decisions of spec s (its tasks' too) with State and
// Locked filled in. Every list of decisions in the engine goes through it or,
// for spec progress, through tenantDecisions; a single tx.GetDecision read
// leaves Locked unset, so check Open() only on decisions from these lists.
func decisionsOf(ctx context.Context, tx *store.Tx, t sdd.TenantID, s sdd.Spec) ([]sdd.Decision, error) {
	ds, err := tx.ListDecisions(ctx, t, s.ID)
	sdd.MarkLocked(ds)
	return ds, err
}

// tenantDecisions returns the decisions of every spec of the tenant with State
// and Locked filled in (a parent is of the same spec, so one pass marks them all).
func tenantDecisions(ctx context.Context, tx *store.Tx, t sdd.TenantID) ([]sdd.Decision, error) {
	ds, err := tx.ListTenantDecisions(ctx, t)
	sdd.MarkLocked(ds)
	return ds, err
}

// Decide chooses an option of an existing decision (choosing again changes
// it), records an own answer, marks it replaced by a newer decision of its
// spec, or withdraws it. Ask stores a request for more information and only an
// open decision takes one. A replaced or withdrawn decision accepts no further
// action (sdd.ErrConflict).
func (e *Engine) Decide(ctx context.Context, p sdd.Principal, id int64, in sdd.DecideInput) (d sdd.Decision, err error) {
	err = e.write(ctx, p, sdd.RoleWrite, func(tx *store.Tx) error {
		if err := in.Validate(); err != nil {
			return err
		}
		if d, err = tx.GetDecision(ctx, p.TenantID, id); err != nil {
			return err
		}
		s, err := tx.SpecByName(ctx, p.TenantID, d.Spec)
		if err != nil {
			return err
		}
		if err := writable(s); err != nil {
			return err
		}
		// Lock the spec as card writes do, then read the decision again: under
		// READ COMMITTED two calls would otherwise both see it open (and each
		// other's targets unretired), so two replacements, or A and B replacing
		// each other, could both succeed.
		if err := tx.LockSpec(ctx, p.TenantID, s.ID); err != nil {
			return err
		}
		if s, err = lockedSpec(ctx, tx, p.TenantID, s); err != nil {
			return err
		}
		ds, err := decisionsOf(ctx, tx, p.TenantID, s)
		if err != nil {
			return err
		}
		if d, err = pick(ds, id); err != nil {
			return err
		}
		if d.Retired() {
			return fmt.Errorf("%w: decision %d is %s", sdd.ErrConflict, id, retiredState(d))
		}
		op := sdd.OpDecided
		agentAnswer := p.Agent != "" && (in.Chosen != nil || in.Answer != "" || len(in.Options) > 0)
		if agentAnswer {
			if err := agentOwns(ctx, tx, p, s, "decides"); err != nil {
				return err
			}
		}
		answering := in.Chosen != nil || in.Answer != "" || in.Ask != ""
		if d.Locked && answering {
			parent, _ := pick(ds, d.Parent)
			return fmt.Errorf("%w: decision %d is locked until decision %d has option %d chosen", sdd.ErrConflict, id, parent.ID, d.ParentOption)
		}
		if agentAnswer && (d.Chosen >= 0 || d.Answer != "") {
			return fmt.Errorf("%w: decision %d is already decided", sdd.ErrConflict, id)
		}
		if err := frozen(s, d, in); err != nil {
			return err
		}
		switch {
		case in.Chosen != nil:
			check := sdd.DecisionInput{Question: d.Question, Options: d.Options, Recommended: d.Recommended, Chosen: *in.Chosen, Note: in.Note}
			if err := check.Validate(); err != nil {
				return err
			}
			if err := tx.SetDecision(ctx, p.TenantID, id, *in.Chosen, in.Note, p.Subject); err != nil {
				return err
			}
		case in.Answer != "":
			op = sdd.OpAnswered
			if err := tx.SetDecisionAnswer(ctx, p.TenantID, id, in.Answer, in.Note, p.Subject); err != nil {
				return err
			}
		case len(in.Options) > 0:
			op = "options_edited"
			if err := editOptions(ctx, tx, p.TenantID, ds, d, in.Options, in.Note); err != nil {
				return err
			}
		case in.Ask != "":
			if !d.Open() {
				return fmt.Errorf("%w: decision %d is already answered", sdd.ErrConflict, id)
			}
			op = sdd.OpInfoRequested
			if err := tx.SetInfoRequest(ctx, p.TenantID, id, in.Ask); err != nil {
				return err
			}
		case in.ReplacedBy != 0:
			if inBranch(ds, id, in.ReplacedBy) {
				return fmt.Errorf("%w: a decision cannot be replaced by itself or one of its follow-ups", sdd.ErrInvalid)
			}
			target, err := tx.GetDecision(ctx, p.TenantID, in.ReplacedBy)
			if err != nil {
				return err
			}
			if err := replaceable(target, s); err != nil {
				return err
			}
			op = "replaced"
			if err := tx.RetireDecision(ctx, p.TenantID, id, in.ReplacedBy, in.Note); err != nil {
				return err
			}
		default:
			op = "withdrawn"
			if err := tx.RetireDecision(ctx, p.TenantID, id, 0, in.Note); err != nil {
				return err
			}
		}
		old := d
		after, err := decisionsOf(ctx, tx, p.TenantID, s)
		if err != nil {
			return err
		}
		if d, err = pick(after, id); err != nil {
			return err
		}
		detail := decisionDetail(d, op)
		if op == sdd.OpDecided || op == sdd.OpAnswered {
			detail = withPrevious(detail, old, d)
		}
		if err := record(ctx, tx, p, s.ID, decisionEntity(s, d), sdd.EvDecision, detail); err != nil {
			return err
		}
		return recordReady(ctx, tx, p, s, id, openDecisions(ds), after)
	})
	return d, err
}

// inBranch reports whether decision id is root or one of its follow-ups at any
// depth; retiring root would lock such a decision for good.
func inBranch(ds []sdd.Decision, root, id int64) bool {
	for hops := 0; id != 0 && hops <= len(ds); hops++ {
		if id == root {
			return true
		}
		d, err := pick(ds, id)
		if err != nil {
			return false
		}
		id = d.Parent
	}
	return false
}

// pick returns the decision with id from ds.
func pick(ds []sdd.Decision, id int64) (sdd.Decision, error) {
	for _, d := range ds {
		if d.ID == id {
			return d, nil
		}
	}
	return sdd.Decision{}, sdd.NotFound("decision %d", id)
}

// frozen refuses with sdd.ErrConflict an action that changes the answer of a
// decided decision unless the spec is a draft or in review; retiring a decided
// decision (replaced_by, withdraw, or replaces on decision_add) or editing its
// options changes it too. A first answer, the same choice again, and retiring
// an open decision are allowed.
func frozen(s sdd.Spec, d sdd.Decision, in sdd.DecideInput) error {
	if d.Chosen < 0 && d.Answer == "" || s.Status == sdd.SpecDraft || s.Status == sdd.SpecReview {
		return nil
	}
	if (in.Chosen != nil && *in.Chosen != d.Chosen) || (in.Answer != "" && in.Answer != d.Answer) || in.ReplacedBy != 0 || in.Withdraw || len(in.Options) > 0 {
		return fmt.Errorf("%w: answers are frozen once the spec is approved (decision %d is decided)", sdd.ErrConflict, d.ID)
	}
	return nil
}

// editOptions replaces the option list of d by edits (kept ids, new ids above
// every id in use or referenced) and remaps recommended and chosen by option id. It refuses with
// sdd.ErrConflict to drop the chosen option or one a live follow-up of ds hangs on.
func editOptions(ctx context.Context, tx *store.Tx, t sdd.TenantID, ds []sdd.Decision, d sdd.Decision, edits []sdd.OptionEdit, note string) error {
	// A new id is above every id the decision has and every parent_option that
	// points at it, retired follow-ups included, so an id is never reused while
	// something still refers to it.
	next := slices.Max(d.OptionIDs)
	for _, c := range ds {
		if c.Parent == d.ID {
			next = max(next, c.ParentOption)
		}
	}
	texts := make([]string, len(edits))
	ids := make([]int, len(edits))
	for i, o := range edits {
		texts[i], ids[i] = o.Text, o.ID
		switch {
		case o.ID == 0:
			next++
			ids[i] = next
		case d.OptionIndex(o.ID) < 0:
			return fmt.Errorf("%w: decision %d has no option id %d (option_ids %v)", sdd.ErrInvalid, d.ID, o.ID, d.OptionIDs)
		}
	}
	for _, id := range d.OptionIDs {
		if slices.Contains(ids, id) {
			continue
		}
		if d.ChosenID() == id {
			return fmt.Errorf("%w: option id %d is the chosen option of decision %d", sdd.ErrConflict, id, d.ID)
		}
		for _, c := range ds {
			if c.Parent == d.ID && c.ParentOption == id && !c.Retired() {
				return fmt.Errorf("%w: option id %d of decision %d has the follow-up decision %d", sdd.ErrConflict, id, d.ID, c.ID)
			}
		}
	}
	index := func(i int) int { // the new position of the option now at index i, -1 for none
		if i < 0 {
			return -1
		}
		return slices.Index(ids, d.OptionIDs[i])
	}
	return tx.SetDecisionOptions(ctx, t, d.ID, texts, ids, index(d.Recommended), index(d.Chosen), note)
}

func retiredState(d sdd.Decision) string {
	if d.Withdrawn {
		return "withdrawn"
	}
	return "replaced by decision " + strconv.FormatInt(d.ReplacedBy, 10)
}

// replaceable checks that d may take part in a replacement within spec s: it
// belongs to s (sdd.ErrInvalid) and is not itself replaced or withdrawn
// (sdd.ErrConflict), which also rules out loops.
func replaceable(d sdd.Decision, s sdd.Spec) error {
	if d.Spec != s.Name {
		return fmt.Errorf("%w: decision %d belongs to spec %s, not %s", sdd.ErrInvalid, d.ID, d.Spec, s.Name)
	}
	if d.Retired() {
		return fmt.Errorf("%w: decision %d is %s", sdd.ErrConflict, d.ID, retiredState(d))
	}
	return nil
}

// decisionEntity is the spec or task a decision belongs to.
func decisionEntity(s sdd.Spec, d sdd.Decision) sdd.Ref {
	if d.Task != nil {
		return *d.Task
	}
	return s.Ref()
}

func decisionDetail(d sdd.Decision, op string) map[string]string {
	m := map[string]string{"decision": strconv.FormatInt(d.ID, 10), "op": op}
	if d.Chosen >= 0 {
		m["chosen"] = d.Options[d.Chosen]
	} else if d.Answer != "" {
		m["chosen"] = d.Answer
	}
	if d.InfoRequest != "" {
		m["request"] = d.InfoRequest
	}
	if d.ReplacedBy != 0 {
		m["replaced_by"] = strconv.FormatInt(d.ReplacedBy, 10)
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
		out, err = decisionsOf(ctx, tx, p.TenantID, s)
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
		sep := "\n\n"
		if fence := sdd.OpenFence(c.Body); fence != "" {
			sep = "\n" + fence + sep // a marker inside a code fence would stay code
		}
		body = c.Body + sep + body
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
