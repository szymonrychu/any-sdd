package ragpush

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// resolveMarkers replaces each decision marker line of body with the rendered
// decision and each rag marker with a markdown link to the document (the text
// <collection>/<path> when ragURL is empty). A marker of a decision that is not
// in byID stays as text.
func resolveMarkers(body string, byID map[int64]sdd.Decision, ragURL string) string {
	if len(byID) == 0 && !strings.Contains(body, "[[rag:") {
		return body
	}
	var b strings.Builder
	for _, part := range sdd.SplitDecisions(body) {
		d, replaces, ok := sdd.ResolveDecision(byID, part.Decision)
		switch {
		case part.Decision == 0:
			b.WriteString(sdd.ReplaceRAG(part.Text, func(r sdd.RAGRef) string {
				if ragURL == "" {
					return r.String()
				}
				return "[" + r.String() + "](" + r.URL(ragURL) + ")"
			}))
		case ok:
			b.WriteString(decisionBlock(d, replaces, byID))
		default:
			b.WriteString(sdd.DecisionMarker(part.Decision) + "\n")
		}
	}
	return strings.TrimSuffix(b.String(), "\n") + trailingNewline(body)
}

func trailingNewline(body string) string {
	if strings.HasSuffix(body, "\n") {
		return "\n"
	}
	return ""
}

func decisionState(d sdd.Decision) string {
	switch {
	case d.Withdrawn:
		return "withdrawn"
	case d.ReplacedBy != 0:
		return "replaced by decision " + strconv.FormatInt(d.ReplacedBy, 10)
	case d.Locked:
		return "locked"
	case d.Open():
		return "open"
	}
	return "answered"
}

// decisionBlock renders one decision with its options, the recommended and
// chosen ones marked, and who answered when.
func decisionBlock(d sdd.Decision, replaces []int64, byID map[int64]sdd.Decision) string {
	var b strings.Builder
	fmt.Fprintf(&b, "**Decision %d (%s):** %s\n\n", d.ID, decisionState(d), d.Question)
	if line := followUpLine(d, byID); line != "" {
		b.WriteString(line + ".\n\n")
	}
	if len(replaces) > 0 {
		ids := make([]string, len(replaces))
		for i, id := range replaces {
			ids[i] = strconv.FormatInt(id, 10)
		}
		fmt.Fprintf(&b, "Replaces decision %s.\n\n", strings.Join(ids, ", "))
	}
	for i, o := range d.Options {
		b.WriteString("- " + o)
		if i == d.Recommended {
			b.WriteString(" (recommended)")
		}
		if i == d.Chosen {
			b.WriteString(" (chosen)")
		}
		b.WriteString("\n")
	}
	if d.Answer != "" {
		fmt.Fprintf(&b, "\nOwn answer: %s\n", d.Answer)
	}
	if d.DecidedAt != nil {
		fmt.Fprintf(&b, "\nAnswered by %s on %s.\n", d.DecidedBy, d.DecidedAt.UTC().Format("2006-01-02"))
	}
	if d.Note != "" {
		fmt.Fprintf(&b, "\nNote: %s\n", d.Note)
	}
	return b.String()
}

// renderDecisionIndex lists every decision of the spec and its tasks, placed
// in a document or not, so each is searchable.
func renderDecisionIndex(ds []sdd.Decision) string {
	byID := make(map[int64]sdd.Decision, len(ds))
	for _, d := range ds {
		byID[d.ID] = d
	}
	if len(ds) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n## Decisions\n\n")
	for _, d := range ds {
		fmt.Fprintf(&b, "- Decision %d (%s)", d.ID, decisionState(d))
		if d.Task != nil {
			fmt.Fprintf(&b, " on %s", d.Task)
		}
		fmt.Fprintf(&b, ": %s", d.Question)
		if line := followUpLine(d, byID); line != "" {
			fmt.Fprintf(&b, " (%s)", line)
		}
		if d.Chosen >= 0 {
			fmt.Fprintf(&b, " Answer: %s.", d.Options[d.Chosen])
		} else if d.Answer != "" {
			fmt.Fprintf(&b, " Answer: %s.", d.Answer)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// followUpLine says which parent option a follow-up decision hangs under
// ("" for a root), so a reader of the text sees the tree.
func followUpLine(d sdd.Decision, byID map[int64]sdd.Decision) string {
	if d.Parent == 0 {
		return ""
	}
	line := "Follow-up of decision " + strconv.FormatInt(d.Parent, 10)
	if p, ok := byID[d.Parent]; ok {
		if i := slices.Index(p.OptionIDs, d.ParentOption); i >= 0 && i < len(p.Options) {
			line += " (" + p.Options[i] + ")"
		}
	}
	return line
}
