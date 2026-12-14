package sdd

import "time"

// Comment is an append-only remark on a spec or one of its tasks.
type Comment struct {
	ID        int64     `json:"id"`
	Spec      string    `json:"spec"`
	Task      *Ref      `json:"task,omitempty"` // nil for a comment on the spec
	Body      string    `json:"body"`
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

// Decision is a question with options on a spec or one of its tasks.
// Recommended and Chosen index Options; -1 means none (Chosen -1 is open).
type Decision struct {
	ID          int64      `json:"id"`
	Spec        string     `json:"spec"`
	Task        *Ref       `json:"task,omitempty"`
	Question    string     `json:"question"`
	Options     []string   `json:"options"`
	Recommended int        `json:"recommended"`
	Chosen      int        `json:"chosen"`
	Note        string     `json:"note,omitempty"`
	DecidedBy   string     `json:"decided_by,omitempty"`
	DecidedAt   *time.Time `json:"decided_at,omitempty"`
	CreatedBy   string     `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
}

// Open reports whether no option is chosen yet.
func (d Decision) Open() bool { return d.Chosen < 0 }

// DecisionInput creates a decision; Chosen set records one already taken
// (an import), else it stays open. Card, when not 0, is a card of the same
// spec that gets the decision marker appended to its body in the same write.
type DecisionInput struct {
	Question    string   `json:"question"`
	Options     []string `json:"options"`
	Recommended int      `json:"recommended"`
	Chosen      int      `json:"chosen"`
	Note        string   `json:"note"`
	Card        int      `json:"card,omitempty"`
}

// DecisionFilter narrows ListDecisions; Open nil means any.
type DecisionFilter struct {
	Spec string `json:"spec"`
	Open *bool  `json:"open"`
}

// Validate checks the question, 2 to 10 options and both indexes.
func (in DecisionInput) Validate() error {
	if err := runesBetween("question", in.Question, 1, 500); err != nil {
		return err
	}
	if len(in.Options) < 2 || len(in.Options) > 10 {
		return invalid("a decision has 2 to 10 options")
	}
	for _, o := range in.Options {
		if err := runesBetween("option", o, 1, 500); err != nil {
			return err
		}
	}
	if err := validChoice("recommended", in.Recommended, len(in.Options)); err != nil {
		return err
	}
	if err := validChoice("chosen", in.Chosen, len(in.Options)); err != nil {
		return err
	}
	if in.Card < 0 {
		return invalid("card must not be negative")
	}
	return runesBetween("note", in.Note, 0, 2000)
}

// validChoice allows -1 (none) or an index into n options.
func validChoice(field string, i, n int) error {
	if i < -1 || i >= n {
		return invalid("%s must be -1 (none) or an option index 0 to %d", field, n-1)
	}
	return nil
}

// ValidComment checks a comment body.
func ValidComment(body string) error {
	if len(body) > MaxBody {
		return invalid("body exceeds %d bytes", MaxBody)
	}
	return runesBetween("body", body, 1, MaxBody)
}
