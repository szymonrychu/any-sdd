package web

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// registerDocs adds the document pages: view, versions, edit form and save.
func registerDocs(page pageRegistrar) {
	page("GET /specs/{spec}/docs/{kind}", (*handler).docPage)
	page("GET /specs/{spec}/docs/{kind}/{version}", (*handler).docPage)
	page("GET /specs/{spec}/docs/{kind}/versions", (*handler).docVersions)
	page("GET /specs/{spec}/docs/{kind}/edit", (*handler).docForm)
	page("POST /specs/{spec}/docs/{kind}", (*handler).docSave)
}

// docKind returns the kind in the path, or ErrNotFound for an unknown one.
func docKind(r *http.Request) (sdd.DocKind, error) {
	k := sdd.DocKind(r.PathValue("kind"))
	if !slices.Contains(sdd.DocKinds, k) {
		return "", sdd.ErrNotFound
	}
	return k, nil
}

// splitLines turns a one-per-line textarea into a list, dropping blank lines.
func splitLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func (h *handler) docPage(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	kind, err := docKind(r)
	if err != nil {
		return err
	}
	v := r.PathValue("version")
	if v == "" {
		v = r.URL.Query().Get("version")
	}
	n := 0
	if v != "" {
		if n, err = strconv.Atoi(v); err != nil || n < 1 {
			return sdd.ErrInvalid
		}
	}
	spec := r.PathValue("spec")
	d, err := h.o.Service.GetDoc(r.Context(), p, spec, kind, n)
	if err != nil {
		return err
	}
	h.render(w, r, http.StatusOK, "doc.html", map[string]any{
		"Title": spec + " " + string(kind), "Subject": p.Subject, "Spec": spec, "Kind": kind, "Doc": d,
	})
	return nil
}

func (h *handler) docVersions(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	kind, err := docKind(r)
	if err != nil {
		return err
	}
	spec := r.PathValue("spec")
	vs, err := h.o.Service.ListDocs(r.Context(), p, spec, kind)
	if err != nil {
		return err
	}
	h.render(w, r, http.StatusOK, "docversions.html", map[string]any{
		"Title": spec + " " + string(kind) + " versions", "Subject": p.Subject, "Spec": spec, "Kind": kind, "Versions": vs,
	})
	return nil
}

// docForm prefills the form with the latest version; a kind with no version
// yet gets an empty form.
func (h *handler) docForm(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	kind, err := docKind(r)
	if err != nil {
		return err
	}
	spec := r.PathValue("spec")
	d, err := h.o.Service.GetDoc(r.Context(), p, spec, kind, 0)
	if err != nil && !errors.Is(err, sdd.ErrNotFound) {
		return err
	}
	ip := sdd.ImplPlan{}
	if d.ImplPlan != nil {
		ip = *d.ImplPlan
	}
	h.render(w, r, http.StatusOK, "docform.html", map[string]any{
		"Title": "Edit " + spec + " " + string(kind), "Subject": p.Subject, "Spec": spec, "Kind": kind, "Doc": d,
		"Plan": ip, "Constraints": strings.Join(ip.Constraints, "\n"), "ReviewFocus": strings.Join(ip.ReviewFocus, "\n"),
	})
	return nil
}

func (h *handler) docSave(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	kind, err := docKind(r)
	if err != nil {
		return err
	}
	in := sdd.DocInput{Kind: kind, Body: r.PostFormValue("body"), Note: r.PostFormValue("note")}
	switch kind {
	case sdd.DocResearch:
		in.Topic = r.PostFormValue("topic")
	case sdd.DocImplPlan:
		in.ImplPlan = &sdd.ImplPlan{
			Goal:         r.PostFormValue("goal"),
			Architecture: r.PostFormValue("architecture"),
			TechStack:    r.PostFormValue("tech_stack"),
			Constraints:  splitLines(r.PostFormValue("constraints")),
			ReviewFocus:  splitLines(r.PostFormValue("review_focus")),
		}
	}
	spec := r.PathValue("spec")
	if _, err := h.o.Service.PutDoc(r.Context(), p, spec, in); err != nil {
		return err
	}
	http.Redirect(w, r, specURL(spec)+"/docs/"+string(kind), http.StatusSeeOther)
	return nil
}
