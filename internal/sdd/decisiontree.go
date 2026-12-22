package sdd

import "strconv"

// Decision states, the value of Decision.State.
const (
	DecisionOpen    = "open"
	DecisionDecided = "decided"
	DecisionLocked  = "locked"
	DecisionRetired = "retired"
)

// OptionIndex returns the index of the option with id, or -1 when the decision
// has none.
func (d Decision) OptionIndex(id int) int {
	for i, o := range d.OptionIDs {
		if o == id {
			return i
		}
	}
	return -1
}

// OptionText returns the text of the option with id, or "" when d has none.
// A decision without ids (an older server) has the ids 1..n.
func (d Decision) OptionText(id int) string {
	i := d.OptionIndex(id)
	if len(d.OptionIDs) == 0 {
		i = id - 1
	}
	if i < 0 || i >= len(d.Options) {
		return ""
	}
	return d.Options[i]
}

// ChosenID returns the id of the chosen option, or 0 when no option is chosen.
func (d Decision) ChosenID() int {
	if d.Chosen < 0 || d.Chosen >= len(d.OptionIDs) {
		return 0
	}
	return d.OptionIDs[d.Chosen]
}

// MarkLocked fills Locked and State of every decision in ds, which must be all
// the decisions of one spec. A follow-up is locked while its parent is retired,
// is itself locked, or has not chosen the option the follow-up belongs under (an
// own answer or no choice on the parent locks every follow-up). Answers inside a
// locked branch are kept and show again when the parent switches back. State is
// retired, then locked, then decided, else open. A parent missing from ds does
// not lock.
func MarkLocked(ds []Decision) {
	byID := make(map[int64]int, len(ds))
	for i, d := range ds {
		byID[d.ID] = i
	}
	memo := make(map[int64]bool, len(ds))
	var locked func(d Decision, hops int) bool
	locked = func(d Decision, hops int) bool {
		if d.Parent == 0 {
			return false
		}
		if v, ok := memo[d.ID]; ok {
			return v
		}
		i, ok := byID[d.Parent]
		if !ok {
			return false
		}
		p := ds[i]
		// parents are set at creation so a chain never loops; the cap guards rows written another way
		v := hops > len(ds) || p.Retired() || p.ChosenID() != d.ParentOption || locked(p, hops+1)
		memo[d.ID] = v
		return v
	}
	for i := range ds {
		d := &ds[i]
		d.Locked = locked(*d, 0)
		switch {
		case d.Retired():
			d.State = DecisionRetired
		case d.Locked:
			d.State = DecisionLocked
		case d.Chosen >= 0 || d.Answer != "":
			d.State = DecisionDecided
		default:
			d.State = DecisionOpen
		}
	}
}

// DecisionsByID indexes ds by decision id.
func DecisionsByID(ds []Decision) map[int64]Decision {
	m := make(map[int64]Decision, len(ds))
	for _, d := range ds {
		m[d.ID] = d
	}
	return m
}

// FollowUpLine says which parent option follow-up d hangs under, e.g.
// "Follow-up of decision 3 (alpine)", or "" for a root.
func FollowUpLine(d Decision, byID map[int64]Decision) string {
	if d.Parent == 0 {
		return ""
	}
	line := "Follow-up of decision " + strconv.FormatInt(d.Parent, 10)
	if p, ok := byID[d.Parent]; ok {
		if o := p.OptionText(d.ParentOption); o != "" {
			line += " (" + o + ")"
		}
	}
	return line
}
