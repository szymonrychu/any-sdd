// Package ragpush renders specs and tasks to Markdown and pushes them to an
// any-rag instance through its public HTTP API.
package ragpush

import (
	"fmt"
	"net/url"
	"strconv"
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

// Input is everything Render needs for one spec. Decisions are those of the
// spec and its tasks; Trees are the working-copy card trees by key; Comments
// are those of the spec and its tasks.
type Input struct {
	View      sdd.SpecView
	Docs      []sdd.Document
	Trees     map[sdd.CardKey][]sdd.OutlineNode
	Tasks     []sdd.Task
	Graph     sdd.Graph
	Decisions []sdd.Decision
	Comments  []sdd.Comment
	Links     Links
}

// Links builds UI links: Base is the public URL of the any-sdd UI (empty for
// site paths) and Tenant names the tenant in the text, since UI links carry none.
type Links struct {
	Base, Tenant string
}

func (l Links) spec(s sdd.Spec) string {
	return strings.TrimRight(l.Base, "/") + "/specs/" + s.Ref().String()
}

// doc is the Document view of one published version.
func (l Links) doc(s sdd.Spec, m sdd.DocMeta) string {
	q := "?version=" + strconv.Itoa(m.Version)
	if m.Topic != "" {
		q += "&topic=" + url.QueryEscape(m.Topic)
	}
	return l.spec(s) + "/outline/" + url.PathEscape(string(m.Kind)) + "/doc" + q
}

// Render returns the files of one spec: index.md, one file per document kind in
// docs (research with a topic as research-<topic>.md), and tasks.md when there
// are tasks. Decision markers in document bodies become the rendered decision;
// index.md lists all of them.
func Render(in Input) []File {
	v := in.View
	name := v.Spec.Name
	byID := make(map[int64]sdd.Decision, len(in.Decisions))
	for _, d := range in.Decisions {
		byID[d.ID] = d
	}
	var out []File
	add := func(kind, base, body string) {
		out = append(out, File{
			Path: "specs/" + name + "/" + base + ".md",
			Body: body,
			Meta: map[string]string{"sdd_spec": name, "sdd_kind": kind, "sdd_status": string(v.Spec.Status),
				"sdd_ref": v.Spec.Ref().String(), "sdd_tenant": in.Links.Tenant},
		})
	}
	add("index", "index", renderIndex(in))
	for _, d := range in.Docs {
		base, ok := docFile[d.Kind]
		if !ok {
			base = string(d.Kind) // custom kind; sdd.ValidDocKind keeps it off the names above
		}
		if d.Topic != "" {
			base += "-" + slug(d.Topic)
		}
		add(string(d.Kind), base, renderDoc(v.Spec.Title, d, byID))
	}
	if len(in.Tasks) > 0 {
		add("tasks", "tasks", renderTasks(v.Spec.Title, in.Tasks, in.Graph))
	}
	return out
}

func renderIndex(in Input) string {
	v, l := in.View, in.Links
	var b strings.Builder
	fmt.Fprintf(&b, "# %s (%s)\n\n- Spec: %s (%s)\n- Tenant: %s\n- Link: %s\n- Status: %s\n- Labels: %s\n",
		v.Spec.Title, v.Spec.Ref(), v.Spec.Name, v.Spec.Ref(), l.Tenant, l.spec(v.Spec), v.Spec.Status, strings.Join(v.Spec.Labels, ", "))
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
		kind := string(d.Kind)
		if d.Topic != "" {
			kind += " (" + d.Topic + ")"
		}
		fmt.Fprintf(&b, "- %s version %d: %s\n", kind, d.Version, l.doc(v.Spec, d))
	}
	b.WriteString(renderDecisionIndex(in.Decisions))
	fmt.Fprintf(&b, "\n## Graph\n\n```mermaid\n%s```\n", sdd.Mermaid(in.Graph))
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
