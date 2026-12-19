package web

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// registerOutline adds the document view of a card tree and its publish form.
func registerOutline(page pageRegistrar) {
	page("GET /specs/{spec}/outline", (*handler).newDocument)
	page("GET /specs/{spec}/outline/{kind}", (*handler).outlinePage)
	page("POST /specs/{spec}/outline/{kind}/import", (*handler).outlineImport)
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
	Parts []bodyPart
}

// flattenCards lists the tree depth first with the heading level of each card.
func flattenCards(tree []sdd.OutlineNode, byID map[int64]sdd.Decision) []docCard {
	var out []docCard
	sdd.WalkCards(tree, func(level int, n sdd.OutlineNode) {
		out = append(out, docCard{ID: n.ID, Level: level, Title: n.Title, Parts: bodyParts(n.Body, byID)})
	})
	return out
}

func treeKey(r *http.Request) (sdd.CardKey, error) {
	kind, err := docKind(r)
	return sdd.CardKey{Kind: kind, Topic: r.FormValue("topic")}, err
}

// versionPick is the published versions of a tree (newest first) and the one
// the request chose with ?version=N; N 0 is the working copy.
type versionPick struct {
	Metas []sdd.DocMeta
	N     int
	Doc   sdd.Document
}

// pickVersion lists the published versions of key and, when ?version=N is
// given, reads that one: a non-integer or N below 1 is ErrInvalid and a
// version the tree does not have is ErrNotFound.
func (h *handler) pickVersion(p sdd.Principal, r *http.Request, spec string, key sdd.CardKey) (versionPick, error) {
	var vp versionPick
	if v := r.FormValue("version"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return vp, sdd.ErrInvalid
		}
		vp.N = n
	}
	metas, err := h.o.Service.ListDocs(r.Context(), p, spec, key.Kind)
	if err != nil {
		return vp, err
	}
	vp.Metas = slices.DeleteFunc(slices.Clone(metas), func(m sdd.DocMeta) bool { return m.Topic != key.Topic })
	slices.SortFunc(vp.Metas, func(a, b sdd.DocMeta) int { return b.Version - a.Version })
	if vp.N == 0 {
		return vp, nil
	}
	if !slices.ContainsFunc(vp.Metas, func(m sdd.DocMeta) bool { return m.Version == vp.N }) {
		return vp, sdd.NotFound("%s version %d", key.Kind, vp.N)
	}
	vp.Doc, err = h.o.Service.GetDoc(r.Context(), p, spec, key.Kind, vp.N)
	return vp, err
}

func (h *handler) outlineDoc(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	key, err := treeKey(r)
	if err != nil {
		return err
	}
	spec := r.PathValue("spec")
	vp, err := h.pickVersion(p, r, spec, key)
	if err != nil {
		return err
	}
	byID, err := h.decisionsByID(r, p, spec)
	if err != nil {
		return err
	}
	data := map[string]any{
		"Title": spec + " " + string(key.Kind) + " document", "Subject": p.Subject, "Spec": spec, "Kind": key.Kind, "Topic": key.Topic,
		"TopicQuery": url.QueryEscape(key.Topic), "Versions": vp.Metas, "Version": vp.N,
		"PickAction": specURL(spec) + "/outline/" + string(key.Kind) + "/doc",
	}
	ip := sdd.ImplPlan{}
	if vp.N > 0 {
		data["Parts"] = bodyParts(vp.Doc.Body, byID)
		if vp.Doc.ImplPlan != nil {
			ip = *vp.Doc.ImplPlan
		}
		data["Plan"] = ip
	} else {
		tree, err := h.o.Service.Outline(r.Context(), p, spec, key)
		if err != nil {
			return err
		}
		// The latest impl_plan version prefills the header fields.
		if key.Kind == sdd.DocImplPlan {
			d, err := h.o.Service.GetDoc(r.Context(), p, spec, key.Kind, 0)
			if err != nil && !errors.Is(err, sdd.ErrNotFound) {
				return err
			}
			if d.ImplPlan != nil {
				ip = *d.ImplPlan
			}
		}
		data["Cards"] = flattenCards(tree, byID)
		data["Plan"], data["Constraints"], data["ReviewFocus"] = ip, strings.Join(ip.Constraints, "\n"), strings.Join(ip.ReviewFocus, "\n")
	}
	h.render(w, r, http.StatusOK, "outlinedoc.html", data)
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
	http.Redirect(w, r, docURL(spec, sdd.DocMeta{Kind: kind, Topic: key.Topic, Version: d.Version}), http.StatusSeeOther)
	return nil
}

// outCard is one card of the tree on the outline page. State is "active",
// "trail" (an ancestor of the active card), "child" (a child of it) or empty.
// Line is "hot" when the connector into the card lies on the highlighted path
// (the trail and the active card's children) and "pass" when that path runs
// past the card to a later sibling; Dim marks branches off the active one.
type outCard struct {
	sdd.Card
	State, Line string
	Dim         bool
	Kids        []outCard
	Href, Zoom  string
	Parts       []bodyPart
}

// Class is the class list of the card's tree node.
func (c outCard) Class() string {
	cls := c.Line
	if c.Dim {
		cls = strings.TrimSpace(cls + " dim")
	}
	return cls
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

// buildTree marks every card relative to the active one and returns the
// tree, the active card and the depth of the deepest card (1 for a lone root).
func buildTree(roots []sdd.OutlineNode, key sdd.CardKey, active, zoom int, byID map[int64]sdd.Decision) (tree []outCard, act *outCard, depth int) {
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
	// branch is the first-level card above the active one, or 0 when the
	// active card is a root: cards outside it are dimmed.
	branch := active
	for branch != 0 && parent[branch] != 0 && parent[parent[branch]] != 0 {
		branch = parent[branch]
	}
	if parent[branch] == 0 {
		branch = 0
	}
	var mark func(ns []sdd.OutlineNode, d int, dim bool) []outCard
	mark = func(ns []sdd.OutlineNode, d int, dim bool) []outCard {
		if len(ns) > 0 {
			depth = max(depth, d)
		}
		out := make([]outCard, len(ns))
		last := -1
		for i, n := range ns {
			c := outCard{Card: n.Card, Dim: dim || (d == 2 && branch != 0 && n.ID != branch), Href: outlineQuery(key, n.ID, zoom), Zoom: outlineQuery(key, n.ID, n.ID), Parts: bodyParts(n.Body, byID)}
			switch {
			case n.ID == active:
				c.State = "active"
			case trail[n.ID]:
				c.State = "trail"
			case parent[n.ID] == active && active != 0:
				c.State = "child"
			}
			if c.State != "" {
				c.Line, last = "hot", i
			}
			c.Kids = mark(n.Children, d+1, c.Dim)
			out[i] = c
		}
		for i := 0; i < last; i++ {
			if out[i].Line == "" {
				out[i].Line = "pass"
			} else {
				out[i].Line = "hot pass"
			}
		}
		return out
	}
	tree = mark(roots, 1, false)
	var find func(cs []outCard) *outCard
	find = func(cs []outCard) *outCard {
		for i := range cs {
			if cs[i].State == "active" {
				return &cs[i]
			}
			if a := find(cs[i].Kids); a != nil {
				return a
			}
		}
		return nil
	}
	return tree, find(tree), depth
}

// outlineKinds are the tabs of the editor header; research needs a topic.
var outlineKinds = []sdd.DocKind{sdd.DocPlan, sdd.DocImplPlan, sdd.DocRetro}

// outlineImport builds the tree from pasted markdown or from the latest
// published document (from_document), then opens it.
func (h *handler) outlineImport(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	key, err := treeKey(r)
	if err != nil {
		return err
	}
	spec := r.PathValue("spec")
	in := sdd.OutlineImport{CardKey: key, Markdown: r.PostFormValue("markdown"), Title: r.PostFormValue("title"),
		SplitLevel: intParam(r, "split_level"), FromDocument: r.PostFormValue("from_document") != ""}
	if _, err := h.o.Service.ImportOutline(r.Context(), p, spec, in); err != nil {
		return err
	}
	http.Redirect(w, r, specURL(spec)+"/outline/"+url.PathEscape(string(key.Kind))+outlineQuery(key, 0, 0), http.StatusSeeOther)
	return nil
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
	// An empty tree offers to import its latest published document.
	hasDoc := false
	if len(tree) == 0 {
		metas, err := h.o.Service.ListDocs(r.Context(), p, spec, key.Kind)
		if err != nil {
			return err
		}
		hasDoc = slices.ContainsFunc(metas, func(m sdd.DocMeta) bool { return m.Topic == key.Topic })
	}
	kinds := outlineKinds
	if key.Kind.Custom() {
		kinds = append(slices.Clone(outlineKinds), key.Kind)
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
	byID, err := h.decisionsByID(r, p, spec)
	if err != nil {
		return err
	}
	cards, act, depth := buildTree(roots, key, active, zoom, byID)
	isRoot := len(tree) > 0 && active == tree[0].ID
	h.render(w, r, http.StatusOK, "outline.html", map[string]any{
		"Title": spec + " " + string(key.Kind) + " outline", "Subject": p.Subject, "Spec": spec, "Kind": key.Kind,
		"Topic": key.Topic, "Tree": cards, "Active": act, "Empty": len(tree) == 0, "Zoom": zoom, "IsRoot": isRoot,
		"Cols": min(depth, 8), "Kinds": kinds, "HasDoc": hasDoc, "Query": outlineQuery(key, active, zoom),
		"Ops": outOps, "Base": specURL(spec) + "/outline/" + string(key.Kind),
		"DocHref":   specURL(spec) + "/outline/" + string(key.Kind) + "/doc" + outlineQuery(key, 0, 0),
		"Unzoom":    outlineQuery(key, active, 0),
		"EditQuery": outlineQuery(key, 0, zoom),
	})
	return nil
}
