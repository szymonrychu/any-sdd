package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/szymonrychu/any-sdd/internal/sdd"
	"github.com/szymonrychu/any-sdd/internal/store"
)

// originAuthor prefixes every imported author, so it is never a real login.
const originAuthor = "imported:"

// originInfo is who made an item, and when, in the source system.
type originInfo struct {
	Author    string    `json:"author"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"` // specs and tasks; default created_at
}

// originSpec is one line of the import: a spec with everything under it.
type originSpec struct {
	sdd.SpecInput
	Status    sdd.SpecStatus   `json:"status"`
	Origin    originInfo       `json:"origin"`
	Documents []originDoc      `json:"documents"`
	Tasks     []originTask     `json:"tasks"`
	Comments  []originComment  `json:"comments"`
	Decisions []originDecision `json:"decisions"`
}

type originDoc struct {
	ExternalRef string        `json:"external_ref"`
	Kind        sdd.DocKind   `json:"kind"`
	Topic       string        `json:"topic"`
	ImplPlan    *sdd.ImplPlan `json:"impl_plan"`
	Body        string        `json:"body"`
	Note        string        `json:"note"`
	Origin      originInfo    `json:"origin"`
}

type originTask struct {
	ExternalRef string         `json:"external_ref"`
	Title       string         `json:"title"`
	Body        string         `json:"body"`
	Kind        sdd.TaskKind   `json:"kind"`
	Status      sdd.TaskStatus `json:"status"`
	Assignee    string         `json:"assignee"`
	Labels      []string       `json:"labels"`
	PartOf      string         `json:"part_of"`    // external_ref of an earlier task of the spec
	DependsOn   []string       `json:"depends_on"` // external_ref of tasks of this or an earlier spec
	Origin      originInfo     `json:"origin"`
}

type originComment struct {
	ExternalRef string     `json:"external_ref"`
	Task        string     `json:"task"` // external_ref; "" is the spec itself
	Body        string     `json:"body"`
	Origin      originInfo `json:"origin"`
}

type originDecision struct {
	ExternalRef string      `json:"external_ref"`
	Task        string      `json:"task"`
	Question    string      `json:"question"`
	Options     []string    `json:"options"`
	Recommended *int        `json:"recommended"` // absent is none
	Chosen      *int        `json:"chosen"`      // absent is none
	Answer      string      `json:"answer"`      // own answer, instead of chosen
	Note        string      `json:"note"`
	Withdrawn   bool        `json:"withdrawn"`
	Decided     *originInfo `json:"decided"` // required with chosen or answer
	Origin      originInfo  `json:"origin"`
}

// OriginReport counts what an import added and what it found already there, and
// maps the external_ref of every spec and task to its ref here.
type OriginReport struct {
	Tenant  sdd.TenantID      `json:"tenant"`
	Created map[string]int    `json:"created"`
	Skipped map[string]int    `json:"skipped"`
	IDs     map[string]string `json:"ids"`
	seen    map[string]bool   // documents, comments and decisions of this input
}

// once refuses a ref the input lists twice: the second item would be skipped as
// if an earlier run had added it.
func (r *OriginReport) once(kind, ref string) error {
	if r.seen[kind+" "+ref] {
		return fmt.Errorf("%w: the input lists %s external_ref %q twice", sdd.ErrInvalid, kind, ref)
	}
	r.seen[kind+" "+ref] = true
	return nil
}

func (r *OriginReport) count(kind string, created bool) {
	if _, ok := r.Created[kind]; !ok {
		r.Created[kind] = 0
	}
	if created {
		r.Created[kind]++
	} else {
		r.Skipped[kind]++
	}
}

// AdminImportOrigin adds the specs of r (a stream of JSON objects) to p's
// tenant, keeping the dates, authors and external_ref of the source system.
// It is the only path that sets them and it skips the status guards, so it needs
// an admin principal. Each spec is one transaction; a rerun skips what is there.
func (e *Engine) AdminImportOrigin(ctx context.Context, p sdd.Principal, r io.Reader) (OriginReport, error) {
	rep := OriginReport{Tenant: p.TenantID, Created: map[string]int{}, Skipped: map[string]int{}, IDs: map[string]string{}, seen: map[string]bool{}}
	if !p.Admin {
		return rep, fmt.Errorf("%w: an origin import needs an admin principal", sdd.ErrForbidden)
	}
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	for n := 1; ; n++ {
		var in originSpec
		if err := dec.Decode(&in); errors.Is(err, io.EOF) {
			return rep, nil
		} else if err != nil {
			return rep, fmt.Errorf("%w: spec %d: %w", sdd.ErrInvalid, n, err)
		}
		if err := e.st.Tx(ctx, func(tx *store.Tx) error { return importOrigin(ctx, tx, p, in, &rep) }); err != nil {
			return rep, fmt.Errorf("spec %d (%s): %w", n, in.ExternalRef, err)
		}
	}
}

// origin checks the fields every imported item needs.
func origin(ref string, o originInfo) (store.Origin, error) {
	if ref == "" || o.Author == "" || o.CreatedAt.IsZero() {
		return store.Origin{}, fmt.Errorf("%w: item %q needs external_ref, origin.author and origin.created_at", sdd.ErrInvalid, ref)
	}
	if o.UpdatedAt.IsZero() {
		o.UpdatedAt = o.CreatedAt
	}
	return store.Origin{By: originAuthor + o.Author, Created: o.CreatedAt, Updated: o.UpdatedAt}, nil
}

func importOrigin(ctx context.Context, tx *store.Tx, p sdd.Principal, in originSpec, rep *OriginReport) error {
	o, err := origin(in.ExternalRef, in.Origin)
	if err != nil {
		return err
	}
	s, err := tx.SpecByExternalRef(ctx, p.TenantID, in.ExternalRef)
	created := errors.Is(err, sdd.ErrNotFound)
	switch {
	case created:
		if err = in.Validate(); err != nil {
			return err
		}
		if err = sdd.ValidWakeLabels(in.Labels); err != nil {
			return err
		}
		if s, err = tx.InsertSpec(ctx, p.TenantID, in.SpecInput, o.By); err != nil {
			return err
		}
		if err = event(ctx, tx, p, s, sdd.EvSpecCreated, nil); err != nil {
			return err
		}
	case err != nil:
		return err
	}
	rep.count("specs", created)
	rep.IDs[in.ExternalRef] = s.Ref().String()
	for _, d := range in.Documents {
		if err := importDoc(ctx, tx, p, s, d, rep); err != nil {
			return err
		}
	}
	tasks, err := importTasks(ctx, tx, p, s, in.Tasks, rep)
	if err != nil {
		return err
	}
	for _, c := range in.Comments {
		if err := importComment(ctx, tx, p, s, tasks, c, rep); err != nil {
			return err
		}
	}
	for _, d := range in.Decisions {
		if err := importDecision(ctx, tx, p, s, tasks, d, rep); err != nil {
			return err
		}
	}
	if !created {
		return nil
	}
	// last, so that the spec ends with its source status and dates
	if in.Status != "" && in.Status != sdd.SpecDraft {
		if _, err := tx.SetSpecStatus(ctx, p.TenantID, s.ID, sdd.SpecDraft, in.Status); err != nil {
			return fmt.Errorf("%w: status %q: %w", sdd.ErrInvalid, in.Status, err)
		}
		if err := event(ctx, tx, p, s, sdd.EvSpecStatus, map[string]string{"from": string(sdd.SpecDraft), "to": string(in.Status), "imported": "true"}); err != nil {
			return err
		}
	}
	return tx.SetSpecOrigin(ctx, p.TenantID, s.ID, o)
}

func importDoc(ctx context.Context, tx *store.Tx, p sdd.Principal, s sdd.Spec, d originDoc, rep *OriginReport) error {
	o, err := origin(d.ExternalRef, d.Origin)
	if err != nil {
		return err
	}
	in := sdd.DocInput{Kind: d.Kind, Topic: d.Topic, ImplPlan: d.ImplPlan, Body: d.Body, Note: d.Note}
	if err := in.Validate(); err != nil {
		return fmt.Errorf("document %s: %w", d.ExternalRef, err)
	}
	if err := rep.once("document", d.ExternalRef); err != nil {
		return err
	}
	has, err := tx.HasDocRef(ctx, p.TenantID, d.Kind, d.ExternalRef)
	if err != nil || has {
		rep.count("documents", false)
		return err
	}
	doc, err := putDocTree(ctx, tx, p, s, in)
	if err != nil {
		return fmt.Errorf("document %s: %w", d.ExternalRef, err)
	}
	rep.count("documents", true)
	return tx.SetDocOrigin(ctx, p.TenantID, s.ID, doc, d.ExternalRef, o)
}

// importTasks adds the tasks of s and then the dependencies of the new ones (an
// earlier run's may have been removed since), and returns the ids of the listed
// tasks by external_ref.
func importTasks(ctx context.Context, tx *store.Tx, p sdd.Principal, s sdd.Spec, in []originTask, rep *OriginReport) (map[string]sdd.TaskID, error) {
	ids := map[string]sdd.TaskID{}
	added := map[string]bool{}
	find := func(ref string) (sdd.TaskID, error) {
		t, err := tx.TaskByExternalRef(ctx, p.TenantID, ref)
		return t.ID, err
	}
	for _, n := range in {
		o, err := origin(n.ExternalRef, n.Origin)
		if err != nil {
			return nil, err
		}
		ti := sdd.TaskInput{Spec: s.Name, Title: n.Title, Body: n.Body, Kind: n.Kind, Status: n.Status, Assignee: n.Assignee,
			Labels: n.Labels, ExternalRef: n.ExternalRef}
		if n.PartOf != "" {
			if ti.PartOf, err = find(n.PartOf); err != nil {
				return nil, err
			}
		}
		if err := ti.Validate(); err != nil {
			return nil, fmt.Errorf("task %s: %w", n.ExternalRef, err)
		}
		t, created, err := createTask(ctx, tx, p, s, ti)
		if err != nil {
			return nil, err
		}
		if created {
			added[n.ExternalRef] = true
			if err := tx.SetTaskOrigin(ctx, p.TenantID, t.ID, o); err != nil {
				return nil, err
			}
		}
		rep.count("tasks", created)
		ids[n.ExternalRef], rep.IDs[n.ExternalRef] = t.ID, t.Ref().String()
	}
	for _, n := range in {
		if !added[n.ExternalRef] {
			continue
		}
		for _, dep := range n.DependsOn {
			to, err := find(dep)
			if err != nil {
				return nil, err
			}
			e := sdd.Edge{From: sdd.Ref{Type: sdd.NodeTask, ID: int64(ids[n.ExternalRef])}, Relation: sdd.RelDependsOn, To: sdd.Ref{Type: sdd.NodeTask, ID: int64(to)}}
			if err := insertEdge(ctx, tx, p, s.ID, e); err != nil && !errors.Is(err, sdd.ErrExists) {
				return nil, err
			}
		}
	}
	return ids, nil
}

// originTarget is the task (0 for the spec) a comment or decision hangs on.
func originTarget(s sdd.Spec, tasks map[string]sdd.TaskID, ref string) (sdd.TaskID, sdd.Ref, error) {
	if ref == "" {
		return 0, s.Ref(), nil
	}
	id, ok := tasks[ref]
	if !ok {
		return 0, sdd.Ref{}, fmt.Errorf("%w: task %q is not listed under this spec", sdd.ErrInvalid, ref)
	}
	return id, sdd.Ref{Type: sdd.NodeTask, ID: int64(id)}, nil
}

func importComment(ctx context.Context, tx *store.Tx, p sdd.Principal, s sdd.Spec, tasks map[string]sdd.TaskID, in originComment, rep *OriginReport) error {
	o, err := origin(in.ExternalRef, in.Origin)
	if err != nil {
		return err
	}
	task, entity, err := originTarget(s, tasks, in.Task)
	if err != nil {
		return err
	}
	if err := sdd.ValidComment(in.Body); err != nil {
		return fmt.Errorf("comment %s: %w", in.ExternalRef, err)
	}
	if err := rep.once("comment", in.ExternalRef); err != nil {
		return err
	}
	has, err := tx.HasCommentRef(ctx, p.TenantID, in.ExternalRef)
	if err != nil || has {
		rep.count("comments", false)
		return err
	}
	c, err := tx.InsertComment(ctx, p.TenantID, s.ID, task, in.Body, o.By)
	if err != nil {
		return err
	}
	if err := record(ctx, tx, p, s.ID, entity, sdd.EvComment, map[string]string{"comment": strconv.FormatInt(c.ID, 10)}); err != nil {
		return err
	}
	rep.count("comments", true)
	return tx.SetCommentOrigin(ctx, p.TenantID, c.ID, in.ExternalRef, o)
}

func importDecision(ctx context.Context, tx *store.Tx, p sdd.Principal, s sdd.Spec, tasks map[string]sdd.TaskID, in originDecision, rep *OriginReport) error {
	o, err := origin(in.ExternalRef, in.Origin)
	if err != nil {
		return err
	}
	task, entity, err := originTarget(s, tasks, in.Task)
	if err != nil {
		return err
	}
	index := func(i *int) int {
		if i == nil {
			return -1
		}
		return *i
	}
	di := sdd.DecisionInput{Question: in.Question, Options: in.Options, Recommended: index(in.Recommended), Chosen: index(in.Chosen), Note: in.Note}
	if err := di.Validate(); err != nil {
		return fmt.Errorf("decision %s: %w", in.ExternalRef, err)
	}
	var decided *store.Origin
	if in.Chosen != nil || in.Answer != "" {
		if in.Decided == nil {
			return fmt.Errorf("%w: decision %s is answered and needs decided", sdd.ErrInvalid, in.ExternalRef)
		}
		d, err := origin(in.ExternalRef, *in.Decided)
		if err != nil {
			return err
		}
		decided = &d
	}
	if in.Answer != "" {
		if err := (sdd.DecideInput{Answer: in.Answer}).Validate(); err != nil || in.Chosen != nil {
			return fmt.Errorf("%w: decision %s takes one of chosen and an answer of at most 2000 characters", sdd.ErrInvalid, in.ExternalRef)
		}
	}
	if err := rep.once("decision", in.ExternalRef); err != nil {
		return err
	}
	has, err := tx.HasDecisionRef(ctx, p.TenantID, in.ExternalRef)
	if err != nil || has {
		rep.count("decisions", false)
		return err
	}
	d, err := tx.InsertDecision(ctx, p.TenantID, s.ID, task, di, o.By)
	if err != nil {
		return err
	}
	if in.Answer != "" {
		if err := tx.SetDecisionAnswer(ctx, p.TenantID, d.ID, in.Answer, in.Note, o.By); err != nil {
			return err
		}
	}
	if in.Withdrawn {
		if err := tx.RetireDecision(ctx, p.TenantID, d.ID, 0, ""); err != nil {
			return err
		}
	}
	if err := record(ctx, tx, p, s.ID, entity, sdd.EvDecision, decisionDetail(d, "added")); err != nil {
		return err
	}
	rep.count("decisions", true)
	return tx.SetDecisionOrigin(ctx, p.TenantID, d.ID, in.ExternalRef, o, decided)
}
