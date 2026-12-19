// Package ragpush renders specs and tasks to Markdown and pushes them to an
// any-rag instance through its public HTTP API.
package ragpush

import (
	"fmt"
	"net/url"
	"slices"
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

// card is the cards page of a tree, with card id active unless it is 0.
func (l Links) card(s sdd.Spec, key sdd.CardKey, id int) string {
	q := url.Values{}
	if id != 0 {
		q.Set("card", strconv.Itoa(id))
	}
	if key.Topic != "" {
		q.Set("topic", key.Topic)
	}
	u := l.spec(s) + "/outline/" + url.PathEscape(string(key.Kind))
	if len(q) == 0 {
		return u
	}
	return u + "?" + q.Encode()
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

// Render returns the files of one spec: index.md, one file per document kind
// (research with a topic as research-<topic>.md), one file per card of each
// working-copy tree under <kind-file>/card-<id>.md, and tasks.md when there are
// tasks. A kind with a tree is an outline of its cards; a kind with published
// versions and no tree is its latest published body. Decision markers become
// the rendered decision; index.md lists all of them.
func Render(in Input) []File {
	v := in.View
	name := v.Spec.Name
	byID := make(map[int64]sdd.Decision, len(in.Decisions))
	for _, d := range in.Decisions {
		byID[d.ID] = d
	}
	var out []File
	add := func(kind, base, body string, extra ...string) {
		meta := map[string]string{"sdd_spec": name, "sdd_kind": kind, "sdd_status": string(v.Spec.Status),
			"sdd_ref": v.Spec.Ref().String(), "sdd_tenant": in.Links.Tenant}
		for i := 0; i+1 < len(extra); i += 2 {
			meta[extra[i]] = extra[i+1]
		}
		out = append(out, File{Path: "specs/" + name + "/" + base + ".md", Body: body, Meta: meta})
	}
	add("index", "index", renderIndex(in))
	docs := map[sdd.CardKey]*sdd.Document{}
	var keys []sdd.CardKey
	for i, d := range in.Docs {
		k := sdd.CardKey{Kind: d.Kind, Topic: d.Topic}
		docs[k] = &in.Docs[i]
		keys = append(keys, k)
	}
	for _, k := range v.Trees {
		if docs[k] == nil {
			keys = append(keys, k)
		}
	}
	for _, k := range keys {
		base := kindFile(k)
		latest, tree := docs[k], in.Trees[k]
		if len(tree) == 0 {
			if latest != nil {
				add(string(k.Kind), base, renderDoc(in, *latest, byID))
			}
			continue
		}
		add(string(k.Kind), base, renderOutline(in, k, latest, tree))
		var walk func(nodes []sdd.OutlineNode, path []sdd.Card)
		walk = func(nodes []sdd.OutlineNode, path []sdd.Card) {
			for _, n := range nodes {
				p := append(slices.Clone(path), n.Card)
				extra := []string{"sdd_card", strconv.Itoa(n.ID)}
				if latest != nil {
					extra = append(extra, "sdd_version", strconv.Itoa(latest.Version))
				}
				add("card", base+"/card-"+strconv.Itoa(n.ID), renderCard(in, k, latest, p, byID), extra...)
				walk(n.Children, p)
			}
		}
		walk(tree, nil)
	}
	if len(in.Tasks) > 0 {
		add("tasks", "tasks", renderTasks(v.Spec.Title, in.Tasks, in.Graph))
	}
	return out
}

// kindFile is the file name of a kind under specs/<name>/.
func kindFile(k sdd.CardKey) string {
	base, ok := docFile[k.Kind]
	if !ok {
		base = string(k.Kind) // custom kind; sdd.ValidDocKind keeps it off the names above
	}
	if k.Topic != "" {
		base += "-" + slug(k.Topic)
	}
	return base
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

func kindTitle(b *strings.Builder, k sdd.CardKey, s sdd.Spec) {
	fmt.Fprintf(b, "# %s: %s (%s)\n\n", k.Kind, s.Title, s.Ref())
}

// idLines writes the id lines of a kind file or card document: card 0 is
// none, an empty link is left out.
func idLines(b *strings.Builder, in Input, k sdd.CardKey, latest *sdd.Document, card int, link string) {
	s := in.View.Spec
	fmt.Fprintf(b, "- Spec: %s (%s)\n- Tenant: %s\n- Kind: %s\n", s.Name, s.Ref(), in.Links.Tenant, k.Kind)
	if k.Topic != "" {
		fmt.Fprintf(b, "- Topic: %s\n", k.Topic)
	}
	if card != 0 {
		fmt.Fprintf(b, "- Card: %d\n", card)
	}
	if latest != nil {
		fmt.Fprintf(b, "- Published: version %d: %s\n", latest.Version, in.Links.doc(s, latest.DocMeta))
	} else {
		b.WriteString("- Published: not published yet\n")
	}
	if link != "" {
		fmt.Fprintf(b, "- Link: %s\n", link)
	}
	b.WriteString("\n")
}

func implPlanSections(b *strings.Builder, latest *sdd.Document) {
	if latest == nil || latest.ImplPlan == nil {
		return
	}
	p := latest.ImplPlan
	section(b, "Goal", p.Goal)
	section(b, "Architecture", p.Architecture)
	section(b, "Tech stack", p.TechStack)
	section(b, "Constraints", bullets(p.Constraints))
	section(b, "Review focus", bullets(p.ReviewFocus))
}

// renderDoc is the latest published body of a kind that has no card tree.
func renderDoc(in Input, d sdd.Document, byID map[int64]sdd.Decision) string {
	var b strings.Builder
	k := sdd.CardKey{Kind: d.Kind, Topic: d.Topic}
	kindTitle(&b, k, in.View.Spec)
	idLines(&b, in, k, &d, 0, "")
	implPlanSections(&b, &d)
	b.WriteString(resolveMarkers(d.Body, byID))
	return b.String()
}

// renderOutline is the kind file of a tree: its header and the card titles
// with ids and links; the bodies are in the card documents.
func renderOutline(in Input, k sdd.CardKey, latest *sdd.Document, tree []sdd.OutlineNode) string {
	var b strings.Builder
	kindTitle(&b, k, in.View.Spec)
	idLines(&b, in, k, latest, 0, in.Links.card(in.View.Spec, k, 0))
	implPlanSections(&b, latest)
	b.WriteString("## Cards\n\n")
	var walk func(nodes []sdd.OutlineNode, depth int)
	walk = func(nodes []sdd.OutlineNode, depth int) {
		for _, n := range nodes {
			fmt.Fprintf(&b, "%s- %s (card %d): %s\n", strings.Repeat("  ", depth), n.Title, n.ID, in.Links.card(in.View.Spec, k, n.ID))
			walk(n.Children, depth+1)
		}
	}
	walk(tree, 0)
	return b.String()
}

// renderCard is the document of the last card of path: one heading per
// ancestor and the card itself, so the heading path names its place and ids,
// then its id lines and body.
func renderCard(in Input, k sdd.CardKey, latest *sdd.Document, path []sdd.Card, byID map[int64]sdd.Decision) string {
	c := path[len(path)-1]
	var b strings.Builder
	s := in.View.Spec
	kindTitle(&b, k, s)
	for i, a := range path {
		fmt.Fprintf(&b, "%s %s (card %d)\n\n", strings.Repeat("#", min(i+2, 6)), a.Title, a.ID)
	}
	idLines(&b, in, k, latest, c.ID, in.Links.card(s, k, c.ID))
	b.WriteString(resolveMarkers(c.Body, byID))
	return strings.TrimRight(b.String(), "\n") + "\n"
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
