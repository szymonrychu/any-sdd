package sdd

import (
	"fmt"
	"regexp"
	"slices"
	"unicode/utf8"
)

// MaxBody is the largest document or task body in bytes.
const MaxBody = 1 << 20

var nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,79}$`)

func conflict(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrConflict, fmt.Sprintf(format, a...))
}

var specStatuses = []SpecStatus{SpecDraft, SpecReview, SpecApproved, SpecInProgress, SpecDone, SpecArchived}
var taskStatuses = []TaskStatus{TaskTodo, TaskInProgress, TaskReview, TaskDone, TaskDropped}

var specManual = map[SpecStatus][]SpecStatus{
	SpecDraft:      {SpecReview, SpecArchived},
	SpecReview:     {SpecDraft, SpecArchived},
	SpecApproved:   {SpecInProgress, SpecArchived},
	SpecInProgress: {SpecDone, SpecArchived},
	SpecDone:       {SpecInProgress, SpecArchived},
}

var taskAllowed = map[TaskStatus][]TaskStatus{
	TaskTodo:       {TaskInProgress, TaskDropped},
	TaskInProgress: {TaskReview, TaskTodo, TaskDropped},
	TaskReview:     {TaskDone, TaskInProgress},
	TaskDone:       {TaskTodo},
	TaskDropped:    {TaskTodo},
}

// SpecTransition returns nil when a manual UpdateSpec may move from to to.
func SpecTransition(from, to SpecStatus) error {
	if !slices.Contains(specStatuses, from) || !slices.Contains(specStatuses, to) {
		return invalid("unknown spec status %q or %q", from, to)
	}
	if from == SpecReview && to == SpecApproved {
		return conflict("review to approved is never manual, use approve")
	}
	if slices.Contains(specManual[from], to) {
		return nil
	}
	return conflict("spec cannot go from %s to %s", from, to)
}

// TaskTransition returns nil when a task may move from to to.
func TaskTransition(from, to TaskStatus) error {
	if !slices.Contains(taskStatuses, from) || !slices.Contains(taskStatuses, to) {
		return invalid("unknown task status %q or %q", from, to)
	}
	if slices.Contains(taskAllowed[from], to) {
		return nil
	}
	return conflict("task cannot go from %s to %s", from, to)
}

// ValidName checks a spec name.
func ValidName(name string) error {
	if !nameRE.MatchString(name) {
		return invalid("name %q must match %s", name, nameRE)
	}
	return nil
}

func runesBetween(field, s string, lo, hi int) error {
	if n := utf8.RuneCountInString(s); n < lo || n > hi {
		return invalid("%s must be %d..%d characters", field, lo, hi)
	}
	return nil
}

// Validate checks the input.
func (in SpecInput) Validate() error {
	if err := ValidName(in.Name); err != nil {
		return err
	}
	if err := runesBetween("title", in.Title, 1, 200); err != nil {
		return err
	}
	if len(in.Labels) > 20 {
		return invalid("at most 20 labels")
	}
	for _, l := range in.Labels {
		if err := runesBetween("label", l, 1, 50); err != nil {
			return err
		}
	}
	return nil
}

func validList(field string, items []string) error {
	if len(items) > 50 {
		return invalid("%s has at most 50 items", field)
	}
	for _, s := range items {
		if err := runesBetween(field+" item", s, 1, 500); err != nil {
			return err
		}
	}
	return nil
}

// Validate checks the input.
func (in DocInput) Validate() error {
	if !slices.Contains(DocKinds, in.Kind) {
		return invalid("unknown document kind %q", in.Kind)
	}
	if len(in.Body) > MaxBody {
		return invalid("body exceeds %d bytes", MaxBody)
	}
	if utf8.RuneCountInString(in.Note) > 500 {
		return invalid("note exceeds 500 characters")
	}
	if in.Topic != "" {
		if in.Kind != DocResearch {
			return invalid("topic is only for research documents")
		}
		if utf8.RuneCountInString(in.Topic) > 200 {
			return invalid("topic exceeds 200 characters")
		}
	}
	if in.Kind != DocImplPlan {
		if in.ImplPlan != nil {
			return invalid("impl_plan is only for impl_plan documents")
		}
		return nil
	}
	ip := in.ImplPlan
	if ip == nil {
		return invalid("impl_plan is required for impl_plan documents")
	}
	if err := runesBetween("goal", ip.Goal, 1, 500); err != nil {
		return err
	}
	if utf8.RuneCountInString(ip.Architecture) > 4000 {
		return invalid("architecture exceeds 4000 characters")
	}
	if utf8.RuneCountInString(ip.TechStack) > 500 {
		return invalid("tech_stack exceeds 500 characters")
	}
	if err := validList("constraints", ip.Constraints); err != nil {
		return err
	}
	return validList("review_focus", ip.ReviewFocus)
}

// Validate checks the input.
func (in TaskInput) Validate() error {
	if err := runesBetween("title", in.Title, 1, 200); err != nil {
		return err
	}
	if len(in.Body) > MaxBody {
		return invalid("body exceeds %d bytes", MaxBody)
	}
	if in.Kind != "" && in.Kind != KindTask && in.Kind != KindBlocker {
		return invalid("unknown task kind %q", in.Kind)
	}
	if in.PartOf < 0 {
		return invalid("part_of must not be negative")
	}
	return nil
}

// Validate checks the edge.
func (e Edge) Validate() error {
	if e.Relation != RelPartOf && e.Relation != RelDependsOn {
		return invalid("unknown relation %q", e.Relation)
	}
	for _, r := range []Ref{e.From, e.To} {
		if (r.Type != NodeSpec && r.Type != NodeTask) || r.ID <= 0 {
			return invalid("bad node reference %v", r)
		}
	}
	if e.From == e.To {
		return invalid("self edge on %s", e.From)
	}
	if e.Relation == RelPartOf && (e.From.Type != NodeTask || e.To.Type != NodeTask) {
		return invalid("part_of links a task to a task")
	}
	return nil
}
