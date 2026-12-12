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

// flattenCards lists the tree depth first with the heading level of each card
// (depth plus one, capped at h6, as the compile function does).
func flattenCards(nodes []sdd.OutlineNode, depth int, out []docCard) []docCard {
	for _, n := range nodes {
		out = append(out, docCard{ID: n.ID, Level: min(depth+1, 6), Title: n.Title, Body: renderMarkdown(n.Body)})
		out = flattenCards(n.Children, depth+1, out)
	}
	return out
}

func treeKey(r *http.Request) (sdd.CardKey, error) {
	kind, err := docKind(r)
	return sdd.CardKey{Kind: kind, Topic: r.URL.Query().Get("topic")}, err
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
		"TopicQuery": url.QueryEscape(key.Topic), "Cards": flattenCards(tree, 0, nil),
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
