// Package ragpush renders specs and tasks to Markdown and pushes them to an
// any-rag instance through its public HTTP API.
package ragpush

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// File is one Markdown document for any-rag.
type File struct {
	Path string
	Body string
	Meta map[string]string
}

// docFile maps a document kind to its file name under specs/<name>/.
var docFile = map[sdd.DocKind]string{
	sdd.DocPlan: "plan", sdd.DocResearch: "research", sdd.DocImplPlan: "impl-plan", sdd.DocRetro: "retro",
}

// Render returns the files of one spec: index.md, one file per document kind in
// docs (research with a topic as research-<topic>.md), and tasks.md when there
// are tasks. Decision markers in document bodies become the rendered decision
// from decisions, which are those of the spec and its tasks; index.md lists all
// of them.
func Render(v sdd.SpecView, docs []sdd.Document, tasks []sdd.Task, g sdd.Graph, decisions []sdd.Decision) []File {
	name := v.Spec.Name
	byID := make(map[int64]sdd.Decision, len(decisions))
	for _, d := range decisions {
		byID[d.ID] = d
	}
	var out []File
	add := func(kind, base, body string) {
		out = append(out, File{
			Path: "specs/" + name + "/" + base + ".md",
			Body: body,
			Meta: map[string]string{"sdd_spec": name, "sdd_kind": kind, "sdd_status": string(v.Spec.Status)},
		})
	}
	add("index", "index", renderIndex(v, g, decisions))
	for _, d := range docs {
		base, ok := docFile[d.Kind]
		if !ok {
			base = string(d.Kind) // custom kind; sdd.ValidDocKind keeps it off the names above
		}
		if d.Topic != "" {
			base += "-" + slug(d.Topic)
		}
		add(string(d.Kind), base, renderDoc(v.Spec.Title, d, byID))
	}
	if len(tasks) > 0 {
		add("tasks", "tasks", renderTasks(v.Spec.Title, tasks, g))
	}
	return out
}

func renderIndex(v sdd.SpecView, g sdd.Graph, decisions []sdd.Decision) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n- Spec: %s (%s)\n- Status: %s\n- Labels: %s\n", v.Spec.Title, v.Spec.Name, v.Spec.Ref(), v.Spec.Status, strings.Join(v.Spec.Labels, ", "))
	fmt.Fprintf(&b, "- Progress: %d of %d tasks done (%d%%)\n", v.Progress.Done, v.Progress.Total, v.Progress.Percent)
	if a := v.Approval; a != nil {
		fmt.Fprintf(&b, "- Latest approval: %s by %s on %s", a.Verdict, a.By, a.At.UTC().Format("2006-01-02"))
		if a.Note != "" {
			fmt.Fprintf(&b, ": %s", a.Note)
		}
		b.WriteString("\n")
	}
	b.WriteString("\n## Documents\n\n")
	for _, d := range v.Docs {
		if d.Topic != "" {
			fmt.Fprintf(&b, "- %s (%s) version %d\n", d.Kind, d.Topic, d.Version)
			continue
		}
		fmt.Fprintf(&b, "- %s version %d\n", d.Kind, d.Version)
	}
	b.WriteString(renderDecisionIndex(decisions))
	fmt.Fprintf(&b, "\n## Graph\n\n```mermaid\n%s```\n", sdd.Mermaid(g))
	return b.String()
}

func renderDoc(title string, d sdd.Document, byID map[int64]sdd.Decision) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s: %s\n\n", d.Kind, title)
	if d.Topic != "" {
		fmt.Fprintf(&b, "Topic: %s\n\n", d.Topic)
	}
	if p := d.ImplPlan; p != nil {
		section(&b, "Goal", p.Goal)
		section(&b, "Architecture", p.Architecture)
		section(&b, "Tech stack", p.TechStack)
		section(&b, "Constraints", bullets(p.Constraints))
		section(&b, "Review focus", bullets(p.ReviewFocus))
	}
	b.WriteString(resolveMarkers(d.Body, byID))
	return b.String()
}

func section(b *strings.Builder, head, body string) {
	if body != "" {
		fmt.Fprintf(b, "## %s\n\n%s\n\n", head, body)
	}
}

func bullets(items []string) string {
	var lines []string
	for _, s := range items {
		lines = append(lines, "- "+s)
	}
	return strings.Join(lines, "\n")
}

// renderTasks lists each task with every depends_on target ("Depends on") and
// the unsatisfied ones ("Blocked by"), as the graph's node statuses decide.
func renderTasks(title string, tasks []sdd.Task, g sdd.Graph) string {
	rel := func(t sdd.Task, r sdd.Relation) string {
		var refs []string
		for _, e := range g.Edges {
			if e.From == t.Ref() && e.Relation == r {
				refs = append(refs, e.To.String())
			}
		}
		return strings.Join(refs, ", ")
	}
	status := map[sdd.Ref]string{}
	for _, n := range g.Nodes {
		status[n.Ref] = n.Status
	}
	blocked := sdd.BlockedBy(g.Edges, status)
	var b strings.Builder
	fmt.Fprintf(&b, "# Tasks: %s\n", title)
	for _, t := range tasks {
		var by []string
		for _, r := range blocked[t.Ref()] {
			by = append(by, r.String())
		}
		fmt.Fprintf(&b, "\n## %s %s\n\n- Status: %s\n- Kind: %s\n", t.Ref(), t.Title, t.Status, t.Kind)
		for _, f := range [][2]string{{"Assignee", t.Assignee}, {"Depends on", rel(t, sdd.RelDependsOn)},
			{"Blocked by", strings.Join(by, ", ")}, {"Part of", rel(t, sdd.RelPartOf)}} {
			if f[1] != "" {
				fmt.Fprintf(&b, "- %s: %s\n", f[0], f[1])
			}
		}
		if t.Body != "" {
			fmt.Fprintf(&b, "\n%s\n", t.Body)
		}
	}
	return b.String()
}

// slug lowercases s and keeps letters and digits, joining runs of anything
// else with one hyphen.
func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
			continue
		}
		dash = true
	}
	return b.String()
}
