package sdd

import (
	"regexp"
	"strconv"
	"strings"
)

var markerLine = regexp.MustCompile(`^\s*\[\[decision:([0-9]+)\]\]\s*$`)

// DecisionMarker is the line that places decision id in a card body.
func DecisionMarker(id int64) string { return "[[decision:" + strconv.FormatInt(id, 10) + "]]" }

// BodyPart is a run of text or, when Decision is not 0, one decision marker.
type BodyPart struct {
	Text     string
	Decision int64
}

// SplitDecisions cuts body at the lines holding only a decision marker, outside
// fenced code. Text parts keep their line breaks, so joining them with the
// marker lines gives the body back; an empty body has no parts.
func SplitDecisions(body string) []BodyPart {
	var (
		parts []BodyPart
		text  strings.Builder
		fence string
	)
	flush := func() {
		if text.Len() > 0 {
			parts = append(parts, BodyPart{Text: text.String()})
			text.Reset()
		}
	}
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	for i, line := range lines {
		nl := "\n"
		if i == len(lines)-1 {
			nl = ""
		}
		if !fenceLine(&fence, line) {
			if m := markerLine.FindStringSubmatch(line); m != nil {
				if id, err := strconv.ParseInt(m[1], 10, 64); err == nil && id > 0 {
					flush()
					parts = append(parts, BodyPart{Decision: id})
					continue
				}
			}
		}
		text.WriteString(line + nl)
	}
	flush()
	return parts
}

// fenceLine reports whether line opens, closes or is inside fenced code and
// tracks the open fence in fence. Markdown parsing here shares it.
func fenceLine(fence *string, line string) bool {
	if *fence != "" {
		if strings.HasPrefix(strings.TrimLeft(line, " "), *fence) {
			*fence = ""
		}
		return true
	}
	if m := fenceOpen.FindStringSubmatch(line); m != nil {
		*fence = m[1]
		return true
	}
	return false
}
