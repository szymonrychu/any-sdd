package web

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/szymonrychu/any-sdd/internal/sdd"
)

// registerSpecs adds the spec pages.
func registerSpecs(page pageRegistrar) {
	page("GET /specs", (*handler).specList)
	page("GET /specs/{spec}", (*handler).specPage)
}

func specURL(name string) string { return "/specs/" + url.PathEscape(name) }

func docURL(spec string, kind sdd.DocKind, version int) string {
	return specURL(spec) + "/docs/" + url.PathEscape(string(kind)) + "?version=" + strconv.Itoa(version)
}

var specStatuses = []sdd.SpecStatus{sdd.SpecDraft, sdd.SpecReview, sdd.SpecApproved, sdd.SpecInProgress, sdd.SpecDone, sdd.SpecArchived}

func (h *handler) specList(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	f := sdd.SpecFilter{Status: sdd.SpecStatus(q.Get("status")), Label: q.Get("label")}
	specs, err := h.o.Service.ListSpecs(r.Context(), p, f)
	if err != nil {
		return err
	}
	type row struct {
		Spec     sdd.Spec
		Progress sdd.Progress
	}
	rows := make([]row, 0, len(specs))
	for _, s := range specs {
		var pr sdd.Progress
		if s.Progress != nil {
			pr = *s.Progress
		}
		rows = append(rows, row{s, pr})
	}
	name := "specs.html"
	if isHTMX(r) {
		name = "specrows"
	}
	h.render(w, r, http.StatusOK, name, map[string]any{
		"Title": "Specs", "Subject": p.Subject, "Specs": rows,
		"Status": string(f.Status), "Label": f.Label, "Statuses": specStatuses,
	})
	return nil
}

func (h *handler) specPage(p sdd.Principal, w http.ResponseWriter, r *http.Request) error {
	v, err := h.o.Service.GetSpec(r.Context(), p, r.PathValue("spec"))
	if err != nil {
		return err
	}
	type docRow struct {
		Kind sdd.DocKind
		Meta *sdd.DocMeta
	}
	var docs []docRow
	for _, k := range []sdd.DocKind{sdd.DocPlan, sdd.DocImplPlan, sdd.DocRetro, sdd.DocResearch} {
		row := docRow{Kind: k}
		for i := range v.Docs {
			if v.Docs[i].Kind == k {
				row.Meta = &v.Docs[i]
			}
		}
		docs = append(docs, row)
	}
	h.render(w, r, http.StatusOK, "spec.html", map[string]any{"Title": v.Spec.Name, "Subject": p.Subject, "View": v, "Docs": docs, "Steps": lifecycle(v.Spec.Status)})
	return nil
}

// step is one status of the spec lifecycle stepper: Class is "past", "now" or empty.
type step struct {
	Status sdd.SpecStatus
	Class  string
}

// lifecycle lists the main path of a spec with the current status marked; an
// archived spec is shown as its own last step.
func lifecycle(cur sdd.SpecStatus) []step {
	path := []sdd.SpecStatus{sdd.SpecDraft, sdd.SpecReview, sdd.SpecApproved, sdd.SpecInProgress, sdd.SpecDone}
	if cur == sdd.SpecArchived {
		path = append(path, sdd.SpecArchived)
	}
	now := slices.Index(path, cur)
	out := make([]step, len(path))
	for i, s := range path {
		out[i].Status = s
		switch {
		case i < now:
			out[i].Class = "past"
		case i == now:
			out[i].Class = "now"
		}
	}
	return out
}
