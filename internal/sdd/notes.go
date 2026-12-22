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
// Recommended and Chosen index Options; -1 means none. A decision is open
// while no option is chosen and no own Answer is given. InfoRequest is the
// owner's open request for more information. Parent and ParentOption (an id
// from the parent's OptionIDs) make it a follow-up that stays Locked until that
// option is chosen on the parent; State is open, decided, locked or retired.
// ReplacedBy (another decision of the spec, 0 for none) and Withdrawn retire
// a question without an answer.
type Decision struct {
	ID           int64      `json:"id"`
	Spec         string     `json:"spec"`
	Task         *Ref       `json:"task,omitempty"`
	Question     string     `json:"question"`
	Options      []string   `json:"options"`
	OptionIDs    []int      `json:"option_ids"`
	Parent       int64      `json:"parent,omitempty"`
	ParentOption int        `json:"parent_option,omitempty"`
	Recommended  int        `json:"recommended"`
	Chosen       int        `json:"chosen"`
	State        string     `json:"state"`
	Locked       bool       `json:"locked,omitempty"`
	Answer       string     `json:"answer,omitempty"`
	InfoRequest  string     `json:"info_request,omitempty"`
	Note         string     `json:"note,omitempty"`
	ReplacedBy   int64      `json:"replaced_by,omitempty"`
	Withdrawn    bool       `json:"withdrawn,omitempty"`
	DecidedBy    string     `json:"decided_by,omitempty"`
	DecidedAt    *time.Time `json:"decided_at,omitempty"`
	CreatedBy    string     `json:"created_by"`
	CreatedAt    time.Time  `json:"created_at"`
}

// Open reports whether the question waits for an answer: no option is chosen,
// no own answer is given, it is neither replaced nor withdrawn and it is not
// locked. State and Locked are derived by MarkLocked (the engine fills them).
func (d Decision) Open() bool { return d.Chosen < 0 && d.Answer == "" && !d.Retired() && !d.Locked }

// Retired reports whether the question was replaced or withdrawn.
func (d Decision) Retired() bool { return d.ReplacedBy != 0 || d.Withdrawn }

// DecisionInput creates a decision; Chosen set records one already taken
// (an import), else it stays open. Card, when not 0, is a card of the same
// spec that gets the decision marker appended to its body in the same write.
// Replaces, when not 0, is an older decision of the same spec that is marked
// as replaced by this one in the same write.
type DecisionInput struct {
	Question    string   `json:"question"`
	Options     []string `json:"options"`
	Recommended int      `json:"recommended"`
	Chosen      int      `json:"chosen"`
	Note        string   `json:"note"`
	Card        int      `json:"card,omitempty"`
	Replaces    int64    `json:"replaces,omitempty"`
	// Parent is a decision of the same spec this one is a follow-up of, and
	// ParentOption the id (not the index) of that decision's option it belongs
	// under; both are set or both are 0.
	Parent       int64 `json:"parent,omitempty"`
	ParentOption int   `json:"parent_option,omitempty"`
}

// DecideInput is one action on a decision: choose an option (Chosen), mark it
// replaced by another decision of the spec (ReplacedBy), withdraw it, give an
// own Answer, Ask for more information, or give the full new list of Options.
// Exactly one of the six is set. Note, when not empty, replaces the stored note.
type DecideInput struct {
	Chosen     *int   `json:"chosen,omitempty"`
	Answer     string `json:"answer,omitempty"`
	Ask        string `json:"ask,omitempty"`
	Note       string `json:"note,omitempty"`
	ReplacedBy int64  `json:"replaced_by,omitempty"`
	Withdraw   bool   `json:"withdraw,omitempty"`
	// Options is the whole new option list in order; an entry with an ID keeps
	// that option, ID 0 adds one.
	Options []OptionEdit `json:"options,omitempty"`
}

// OptionEdit is one option in a new option list.
type OptionEdit struct {
	ID   int    `json:"id,omitempty"`
	Text string `json:"text"`
}

// Validate checks that exactly one action is given and the note fits.
func (in DecideInput) Validate() error {
	n := 0
	if in.Chosen != nil {
		n++
		if *in.Chosen < 0 {
			return invalid("chosen must be an option index")
		}
	}
	if in.ReplacedBy != 0 {
		n++
		if in.ReplacedBy < 0 {
			return invalid("replaced_by must be a decision id")
		}
	}
	if in.Withdraw {
		n++
	}
	if in.Answer != "" {
		n++
		if err := runesBetween("answer", in.Answer, 1, 2000); err != nil {
			return err
		}
	}
	if in.Ask != "" {
		n++
		if err := runesBetween("ask", in.Ask, 1, 2000); err != nil {
			return err
		}
	}
	if len(in.Options) > 0 {
		n++
		if err := validOptionEdits(in.Options); err != nil {
			return err
		}
	}
	if n != 1 {
		return invalid("give exactly one of chosen, replaced_by, withdraw, answer, ask and options")
	}
	return runesBetween("note", in.Note, 0, 8000)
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
	if err := validOptionTexts(in.Options); err != nil {
		return err
	}
	if err := validChoice("recommended", in.Recommended, len(in.Options)); err != nil {
		return err
	}
	if err := validChoice("chosen", in.Chosen, len(in.Options)); err != nil {
		return err
	}
	if in.Card < 0 || in.Replaces < 0 {
		return invalid("card and replaces must not be negative")
	}
	if in.Parent < 0 || in.ParentOption < 0 || (in.Parent == 0) != (in.ParentOption == 0) {
		return invalid("parent and parent_option are both set (positive) or both absent")
	}
	return runesBetween("note", in.Note, 0, 8000)
}

// validOptionTexts checks 2 to 10 options of 1 to 500 runes each.
func validOptionTexts(texts []string) error {
	if len(texts) < 2 || len(texts) > 10 {
		return invalid("a decision has 2 to 10 options")
	}
	for _, o := range texts {
		if err := runesBetween("option", o, 1, 500); err != nil {
			return err
		}
	}
	return nil
}

// validOptionEdits checks the option texts and that no id is used twice.
func validOptionEdits(opts []OptionEdit) error {
	texts := make([]string, len(opts))
	for i, o := range opts {
		texts[i] = o.Text
	}
	if err := validOptionTexts(texts); err != nil {
		return err
	}
	seen := map[int]bool{}
	for _, o := range opts {
		if o.ID < 0 || seen[o.ID] {
			return invalid("option ids must be positive and used once")
		}
		seen[o.ID] = o.ID != 0
	}
	return nil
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
