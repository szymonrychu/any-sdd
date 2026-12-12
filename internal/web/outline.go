package web

import (
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// registerOutline adds the document view of a card tree and its publish form.
func registerOutline(page pageRegistrar) {
	page("GET /specs/{spec}/outline/{kind}", (*handler).outlinePage)
	page("POST /specs/{spec}/outline/{kind}/card/{op}", (*handler).cardOpPage)
	page("GET /specs/{spec}/outline/{kind}/cards/{id}/edit", (*handler).cardEditForm)
	page("POST /specs/{spec}/outline/{kind}/cards/{id}/edit", (*handler).cardEditPost)
	page("GET /specs/{spec}/outline/{kind}/doc", (*handler).outlineDoc)
	page("POST /specs/{spec}/outline/{kind}/publish", (*handler).outlinePublish)
}

// docCard is one card of the document view: heading level, title, rendered body.
type docCard struct {
	ID    int
	Level int
	Title string
	Body  template.HTML
}

// flattenCards lists the tree depth first with the heading level of each card.
func flattenCards(tree []sdd.OutlineNode) []docCard {
	var out []docCard
	sdd.WalkCards(tree, func(level int, n sdd.OutlineNode) {
		out = append(out, docCard{ID: n.ID, Level: level, Title: n.Title, Body: renderMarkdown(n.Body)})
	})
	return out
}

func treeKey(r *http.Request) (sdd.CardKey, error) {
	kind, err := docKind(r)
	return sdd.CardKey{Kind: kind, Topic: r.FormValue("topic")}, err
}

func (h *handler) outlineDoc(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	key, err := treeKey(r)
	if err != nil {
		return err
	}
	spec := r.PathValue("spec")
	tree, err := h.o.Service.Outline(r.Context(), p, spec, key)
	if err != nil {
		return err
	}
	// The latest impl_plan version prefills the header fields.
	var ip sdd.ImplPlan
	if key.Kind == sdd.DocImplPlan {
		d, err := h.o.Service.GetDoc(r.Context(), p, spec, key.Kind, 0)
		if err != nil && !errors.Is(err, sdd.ErrNotFound) {
			return err
		}
		if d.ImplPlan != nil {
			ip = *d.ImplPlan
		}
	}
	h.render(w, r, http.StatusOK, "outlinedoc.html", map[string]any{
		"Title": spec + " " + string(key.Kind) + " document", "Subject": p.Subject, "Spec": spec, "Kind": key.Kind, "Topic": key.Topic,
		"TopicQuery": url.QueryEscape(key.Topic), "Cards": flattenCards(tree),
		"Plan": ip, "Constraints": strings.Join(ip.Constraints, "\n"), "ReviewFocus": strings.Join(ip.ReviewFocus, "\n"),
	})
	return nil
}

func (h *handler) outlinePublish(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	kind, err := docKind(r)
	if err != nil {
		return err
	}
	key := sdd.CardKey{Kind: kind, Topic: r.PostFormValue("topic")}
	var header *sdd.ImplPlan
	if kind == sdd.DocImplPlan {
		ip := sdd.ImplPlan{
			Goal:         r.PostFormValue("goal"),
			Architecture: r.PostFormValue("architecture"),
			TechStack:    r.PostFormValue("tech_stack"),
			Constraints:  splitLines(r.PostFormValue("constraints")),
			ReviewFocus:  splitLines(r.PostFormValue("review_focus")),
		}
		if ip.Goal != "" || ip.Architecture != "" || ip.TechStack != "" || len(ip.Constraints) > 0 || len(ip.ReviewFocus) > 0 {
			header = &ip
		}
	}
	spec := r.PathValue("spec")
	d, err := h.o.Service.PublishOutline(r.Context(), p, spec, key, header, r.PostFormValue("note"))
	if err != nil {
		return err
	}
	http.Redirect(w, r, specURL(spec)+"/docs/"+string(kind)+"?version="+strconv.Itoa(d.Version), http.StatusSeeOther)
	return nil
}

// outCard is one card on the outline page; State is "active", "trail" (an
// ancestor of the active card), "child" (a child of it) or empty; Kids counts
// its children.
type outCard struct {
	sdd.Card
	State string
	Kids  int
	Href  string
	Zoom  string
}

// outGroup is the siblings of one parent inside a column.
type outGroup struct {
	Label string
	Cards []outCard
}

// outOp is one button form on the active card; Input names its extra field.
type outOp struct{ Name, Label, Input string }

var outOps = []outOp{
	{"add-child", "add child", "title"}, {"add-sibling", "add sibling after", "title"},
	{"up", "move up", ""}, {"down", "move down", ""}, {"indent", "indent", ""}, {"outdent", "outdent", ""},
	{"split", "split", "at"}, {"join", "join into previous", ""}, {"delete", "delete branch", ""},
}

// outlineQuery builds the query of an outline page link.
func outlineQuery(key sdd.CardKey, card, zoom int) string {
	q := url.Values{}
	if key.Topic != "" {
		q.Set("topic", key.Topic)
	}
	if card > 0 {
		q.Set("card", strconv.Itoa(card))
	}
	if zoom > 0 {
		q.Set("zoom", strconv.Itoa(zoom))
	}
	if len(q) == 0 {
		return ""
	}
	return "?" + q.Encode()
}

func findCard(nodes []sdd.OutlineNode, id int) *sdd.OutlineNode {
	for i := range nodes {
		if nodes[i].ID == id {
			return &nodes[i]
		}
		if n := findCard(nodes[i].Children, id); n != nil {
			return n
		}
	}
	return nil
}

func intParam(r *http.Request, name string) int {
	n, _ := strconv.Atoi(r.FormValue(name))
	return max(n, 0)
}

// buildColumns lays the tree out by depth: column n holds the cards at depth n
// grouped under their parent, marked relative to the active card.
func buildColumns(roots []sdd.OutlineNode, key sdd.CardKey, active, zoom int) (cols [][]outGroup, act *outCard) {
	parent := map[int]int{}
	sdd.WalkCards(roots, func(_ int, n sdd.OutlineNode) {
		for _, c := range n.Children {
			parent[c.ID] = n.ID
		}
	})
	trail := map[int]bool{}
	for id := parent[active]; id != 0; id = parent[id] {
		trail[id] = true
	}
	type group struct {
		label string
		nodes []sdd.OutlineNode
	}
	level := []group{{"root", roots}}
	for len(level) > 0 {
		var col []outGroup
		var next []group
		for _, g := range level {
			og := outGroup{Label: g.label}
			for _, n := range g.nodes {
				c := outCard{Card: n.Card, Kids: len(n.Children), Href: outlineQuery(key, n.ID, zoom), Zoom: outlineQuery(key, n.ID, n.ID)}
				switch {
				case n.ID == active:
					c.State = "active"
				case trail[n.ID]:
					c.State = "trail"
				case parent[n.ID] == active:
					c.State = "child"
				}
				og.Cards = append(og.Cards, c)
				if len(n.Children) > 0 {
					next = append(next, group{"under " + n.Title, n.Children})
				}
			}
			col = append(col, og)
		}
		cols = append(cols, col)
		level = next
	}
	for _, col := range cols {
		for _, g := range col {
			for i := range g.Cards {
				if g.Cards[i].State == "active" {
					act = &g.Cards[i]
				}
			}
		}
	}
	return cols, act
}

func (h *handler) outlinePage(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	key, err := treeKey(r)
	if err != nil {
		return err
	}
	spec := r.PathValue("spec")
	tree, err := h.o.Service.Outline(r.Context(), p, spec, key)
	if err != nil {
		return err
	}
	zoom := intParam(r, "zoom")
	roots := tree
	if z := findCard(tree, zoom); z != nil {
		roots = []sdd.OutlineNode{*z}
	} else {
		zoom = 0
	}
	active := intParam(r, "card")
	if findCard(roots, active) == nil && len(roots) > 0 {
		active = roots[0].ID
	}
	cols, act := buildColumns(roots, key, active, zoom)
	isRoot := len(tree) > 0 && active == tree[0].ID
	h.render(w, r, http.StatusOK, "outline.html", map[string]any{
		"Title": spec + " " + string(key.Kind) + " outline", "Subject": p.Subject, "Spec": spec, "Kind": key.Kind,
		"Topic": key.Topic, "Cols": cols, "Active": act, "Empty": len(tree) == 0, "Zoom": zoom, "IsRoot": isRoot,
		"Ops": outOps, "Base": specURL(spec) + "/outline/" + string(key.Kind),
		"DocHref":   specURL(spec) + "/outline/" + string(key.Kind) + "/doc" + outlineQuery(key, 0, 0),
		"Unzoom":    outlineQuery(key, active, 0),
		"EditQuery": outlineQuery(key, 0, zoom),
	})
	return nil
}
