package engine

import (
	"strings"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// Compile renders a card tree as markdown, depth first: each title is an ATX
// heading at depth+1 (capped at h6) with the body below it, and one blank
// line separates cards.
func Compile(tree []sdd.OutlineNode) string {
	var parts []string
	var walk func([]sdd.OutlineNode, int)
	walk = func(nodes []sdd.OutlineNode, depth int) {
		for _, n := range nodes {
			part := strings.Repeat("#", min(depth+1, 6)) + " " + n.Title
			if body := strings.TrimRight(n.Body, "\n"); body != "" {
				part += "\n\n" + body
			}
			parts = append(parts, part)
			walk(n.Children, depth+1)
		}
	}
	walk(tree, 0)
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "\n\n") + "\n"
}
